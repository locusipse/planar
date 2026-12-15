"""Local SQLite ledger and workspace snapshot migration."""

from contextlib import contextmanager
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import sqlite3

import migrations

import capture
import snapshot


TABLES = ("work_items", "events", "links")


def now():
    return snapshot.stamp(datetime.now(timezone.utc))


@contextmanager
def transaction(directory, database=None):
    directory.mkdir(exist_ok=True, parents=True, mode=0o700)
    db = sqlite3.connect(database or directory / "ledger.db", timeout=15)
    db.row_factory = sqlite3.Row
    try:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("BEGIN IMMEDIATE")
        migrations.apply(db)
        yield db
        db.commit()
    finally:
        db.close()


def item(db, ident):
    row = db.execute("SELECT * FROM work_items WHERE id=?", (ident,)).fetchone()
    if row is None:
        raise ValueError(f"unknown work item {ident}")
    return dict(row)


def export_data(db):
    result = {"schema_version": 1, "exported": now()}
    for table in TABLES:
        result[table] = [
            dict(row) for row in db.execute(f"SELECT * FROM {table} ORDER BY id")
        ]
    result["claims"] = [
        dict(r) for r in db.execute("SELECT * FROM claims ORDER BY item")
    ]
    result["edges"] = [
        dict(r) for r in db.execute("SELECT * FROM edges ORDER BY item,home,target")
    ]
    home = db.execute("SELECT value FROM settings WHERE key='home'").fetchone()
    if home:
        result["home"] = home[0]
    for table in ("parents", "departures", "arrivals"):
        result[table] = [
            dict(row) for row in db.execute(f"SELECT * FROM {table} ORDER BY item")
        ]
    return result


def import_data(db, source, retired=False):
    data = json.loads(source.read_bytes())
    snapshot.decode_snapshot(data)
    if data.get("home") and not retired:
        raise ValueError(
            "a home backup requires restore after taking its previous writer offline"
        )
    payload = {table: data[table] for table in TABLES}
    for table in ("claims", "edges", "parents", "departures", "arrivals"):
        if table in data:
            payload[table] = data[table]
    digest = hashlib.sha256(
        json.dumps(
            [data.get("home"), payload] if data.get("home") else payload, sort_keys=True
        ).encode()
    ).hexdigest()
    prior = db.execute(
        "SELECT value FROM settings WHERE key='workspace_import'"
    ).fetchone()
    if prior and prior[0] == digest:
        return
    if prior or any(
        db.execute(f"SELECT 1 FROM {table} LIMIT 1").fetchone() for table in TABLES
    ):
        raise ValueError(
            "workspace import requires an empty ledger or the same previously imported snapshot"
        )
    if data.get("home"):
        db.execute("INSERT INTO settings VALUES ('home',?)", (data["home"],))
    for table, rows in payload.items():
        columns = [col["name"] for col in db.execute(f"PRAGMA table_info({table})")]
        for row in rows:
            if set(row) != set(columns):
                raise ValueError(f"unexpected columns in {table}")
        statement = f"INSERT INTO {table} ({','.join(columns)}) VALUES ({','.join(':' + c for c in columns)})"
        db.executemany(statement, rows)
    db.execute("INSERT INTO settings VALUES ('workspace_import',?)", (digest,))


def ingest(db, commits):
    # A commit is recorded once per clone, whatever worktree path a record carries.
    db.executemany(
        """INSERT INTO events(time, repo, branch, commit_hash, actor, summary)
        SELECT :time,:repo,:branch,:commit_hash,'unclaimed',:summary
        WHERE NOT EXISTS (
            SELECT 1 FROM events e WHERE e.commit_hash=:commit_hash
            AND coalesce((SELECT clone FROM clones WHERE path=e.repo), e.repo)
              = coalesce((SELECT clone FROM clones WHERE path=:repo), :repo))
        ON CONFLICT(repo,commit_hash) DO NOTHING""",
        commits,
    )


def change_item(db, ident, title, status, step, repos, prs):
    t = now()
    if ident is None:
        cur = db.execute(
            """INSERT INTO work_items(title,status,next_step,repos,prs,created,updated)
            VALUES(?,?,?,'[]','[]',?,?)""",
            (title, status or "active", step, t, t),
        )
        ident = cur.lastrowid
    old = item(db, ident)

    def merged(key, extra):
        return json.dumps(list(dict.fromkeys(json.loads(old[key]) + extra)))

    db.execute(
        """UPDATE work_items SET title=?,status=?,next_step=?,repos=?,prs=?,updated=? WHERE id=?""",
        (
            title if title is not None else old["title"],
            status or old["status"],
            step if step is not None else old["next_step"],
            merged("repos", repos),
            merged("prs", prs),
            t,
            ident,
        ),
    )
    for url in prs:
        add_link(db, ident, "pr", url)
    return ident


def add_link(db, ident, kind, target):
    item(db, ident)
    db.execute(
        """INSERT INTO links(work_item_id,kind,target,added) VALUES(?,?,?,?)
        ON CONFLICT(work_item_id,target) DO NOTHING""",
        (ident, kind, target, now()),
    )
    db.execute("UPDATE work_items SET updated=? WHERE id=?", (now(), ident))


def recorded(db, repo, commit):
    """The recorded commit a reference names, as `planar attribute` finds it.

    A commit is found by its full hash wherever it was recorded: from its
    clone, from any worktree of it, and after the worktree it was made in is
    removed. When two recorded commits share the hash, the one recorded in
    this checkout, then in its clone or a worktree of it, is taken. Without a
    reference, the latest unclaimed commit of this checkout, its clone or a
    worktree of it.
    """
    here = repo or Path.cwd()
    # A removed worktree's path is kept as given, to match what was recorded.
    top = capture.probe(here, "rev-parse", "--show-toplevel") or (str(repo) if repo else "")
    clone = capture.clone_of(here)
    if not clone:
        found = db.execute("SELECT clone FROM clones WHERE path=?", (top,)).fetchone()
        clone = found[0] if found else ""
    local = "(repo=:top OR repo=:clone OR repo IN (SELECT path FROM clones WHERE clone=:clone AND :clone!=''))"
    if not commit:
        if not top and not clone:
            raise ValueError("not a Git repository")
        return db.execute(
            f"""SELECT * FROM events WHERE {local} AND actor='unclaimed'
            AND commit_hash IS NOT NULL ORDER BY time DESC,id DESC LIMIT 1""",
            dict(top=top, clone=clone),
        ).fetchone()
    sha = capture.probe(here, "rev-parse", "--quiet", "--verify", "--end-of-options",
                        commit + "^{commit}") if top else ""
    # Unknown to Git here (another repository, or a removed worktree): a hash
    # or an unambiguous prefix of one, of at least seven digits.
    if sha:
        prefix = sha
    elif 7 <= len(commit) <= 40 and all(ch in "0123456789abcdefABCDEF" for ch in commit):
        prefix = commit.lower()
    else:
        raise ValueError("no matching recorded commit")
    rows = db.execute(
        f"""SELECT *, repo=:top AS exact, {local} AS near FROM events
        WHERE substr(commit_hash,1,length(:prefix))=:prefix AND (:sha='' OR commit_hash=:sha)""",
        dict(top=top, clone=clone, prefix=prefix, sha=sha),
    ).fetchall()
    for pick in (rows, [r for r in rows if r["exact"]], [r for r in rows if r["near"]]):
        if len(pick) == 1:
            return pick[0]
    if rows:
        raise ValueError("ambiguous commit: name its repository with --repo")
    return None


def attribute(db, ident, repo, commit, actor, step):
    row = recorded(db, repo, commit)
    if row is None:
        raise ValueError("no matching recorded commit")
    if row["work_item_id"] not in (None, ident):
        # Moving the observation also writes its previous item's history.
        from ownership import guard

        guard(db, row["work_item_id"], None, None, now())
    # The item names the commit's clone, not the worktree it was made in.
    found = db.execute("SELECT clone FROM clones WHERE path=?", (row["repo"],)).fetchone()
    named = found[0] if found else row["repo"]
    change_item(db, ident, None, None, step, [named] if named else [], [])
    db.execute(
        "UPDATE events SET work_item_id=?,actor=? WHERE id=?",
        (ident, actor or row["actor"], row["id"]),
    )
    return row["commit_hash"]
