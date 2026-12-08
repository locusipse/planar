"""Local SQLite ledger and workspace snapshot migration."""

from contextlib import contextmanager
from datetime import datetime, timezone
import hashlib
import json
import sqlite3

import capture
import snapshot


SCHEMA = """
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS work_items (
    id INTEGER PRIMARY KEY, title TEXT NOT NULL, status TEXT NOT NULL
        CHECK(status IN ('active','blocked','done')), repos TEXT NOT NULL,
    prs TEXT NOT NULL, next_step TEXT NOT NULL, created TEXT NOT NULL, updated TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
    id INTEGER PRIMARY KEY, time TEXT NOT NULL, repo TEXT, branch TEXT, commit_hash TEXT,
    actor TEXT NOT NULL, summary TEXT NOT NULL, work_item_id INTEGER REFERENCES work_items(id),
    UNIQUE(repo, commit_hash)
);
CREATE TABLE IF NOT EXISTS links (
    id INTEGER PRIMARY KEY, work_item_id INTEGER NOT NULL REFERENCES work_items(id),
    kind TEXT NOT NULL, target TEXT NOT NULL, added TEXT NOT NULL, UNIQUE(work_item_id,target)
);

CREATE TABLE IF NOT EXISTS claims (
    item INTEGER PRIMARY KEY REFERENCES work_items(id), generation INTEGER NOT NULL,
    holder TEXT, expires TEXT
);
CREATE TABLE IF NOT EXISTS edges (
    item INTEGER NOT NULL REFERENCES work_items(id),
    home TEXT NOT NULL, target INTEGER NOT NULL CHECK(target > 0),
    PRIMARY KEY(item,home,target)
);
CREATE TABLE IF NOT EXISTS parents (
    item INTEGER PRIMARY KEY REFERENCES work_items(id), home TEXT NOT NULL,
    target INTEGER NOT NULL CHECK(target > 0)
);
CREATE TABLE IF NOT EXISTS departures (
    item INTEGER PRIMARY KEY REFERENCES work_items(id), destination TEXT NOT NULL, packet TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS arrivals (
    receipt TEXT PRIMARY KEY, item INTEGER NOT NULL REFERENCES work_items(id), digest TEXT NOT NULL
);
"""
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
        version = db.execute("PRAGMA user_version").fetchone()[0]
        if version not in (0, 1, 2):
            raise ValueError(f"unsupported database version {version}")
        # A workspace v1 database used a partial commit index and restricted
        # actors to three harness identities. Preserve IDs and rows while
        # allowing named lease holders to append events.
        legacy = db.execute(
            "SELECT 1 FROM sqlite_master WHERE type='index' AND name='events_commit'"
        ).fetchone()
        if version == 1 and legacy:
            db.execute("ALTER TABLE events RENAME TO old_workspace_events")
        for statement in SCHEMA.split(";"):
            if statement.strip():
                db.execute(statement)
        if version == 1 and legacy:
            columns = "id,time,repo,branch,commit_hash,actor,summary,work_item_id"
            db.execute(
                f"INSERT INTO events({columns}) SELECT {columns} FROM old_workspace_events"
            )
            db.execute("DROP TABLE old_workspace_events")
        db.execute("PRAGMA user_version=2")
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
    db.executemany(
        """INSERT INTO events(time, repo, branch, commit_hash, actor, summary)
        VALUES(:time,:repo,:branch,:commit_hash,'unclaimed',:summary)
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


def attribute(db, ident, repo, commit, actor, step):
    if commit:
        sha = capture.git(
            repo, "rev-parse", "--verify", "--end-of-options", commit + "^{commit}"
        )
        row = db.execute(
            "SELECT * FROM events WHERE repo=? AND commit_hash=?", (repo, sha)
        ).fetchone()
    else:
        row = db.execute(
            """SELECT * FROM events WHERE repo=? AND actor='unclaimed'
            AND commit_hash IS NOT NULL ORDER BY time DESC,id DESC LIMIT 1""",
            (repo,),
        ).fetchone()
    if row is None:
        raise ValueError("no matching recorded commit")
    if row["work_item_id"] not in (None, ident):
        # Moving the observation also writes its previous item's history.
        from ownership import guard

        guard(db, row["work_item_id"], None, None, now())
    change_item(db, ident, None, None, step, [repo], [])
    db.execute(
        "UPDATE events SET work_item_id=?,actor=? WHERE id=?",
        (ident, actor or row["actor"], row["id"]),
    )
    return row["commit_hash"]
