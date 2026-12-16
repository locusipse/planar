"""Tracked repositories, the scan of their local Git history, and facts."""

from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import subprocess

import capture
import store

# Merge commits that GitHub makes carry this committer; they are not work. A
# commit with one parent and this committer (the web editor) is.
GITHUB_COMMITTER = "noreply@github.com"
FORMAT = "--format=%H%x09%ct%x09%ce%x09%P%x09%s"
GIT_TIMEOUT = 120
# The most Git processes a scan runs at once: one per clone being read.
MAX_PARALLEL = 8

RECORD_COMMITS = """
INSERT INTO events(time, repo, branch, commit_hash, actor, summary)
SELECT
    strftime('%FT%TZ', j.value ->> 'time', 'unixepoch'), j.value ->> 'repo',
    j.value ->> 'branch', j.value ->> 'hash', 'unclaimed', j.value ->> 'subject'
FROM json_each(?1) AS j
WHERE NOT EXISTS (
    SELECT 1 FROM events AS e WHERE e.commit_hash = j.value ->> 'hash' AND (
        e.repo = ?2 OR e.repo = j.value ->> 'repo'
        OR e.repo IN (SELECT path FROM clones WHERE clone = ?2)
    )
)
ORDER BY j.key
ON CONFLICT (repo, commit_hash) DO NOTHING
"""


def git(clone, *args):
    result = subprocess.run(
        ["git", "-C", str(clone), *args],
        capture_output=True,
        text=True,
        timeout=GIT_TIMEOUT,
    )
    if result.returncode:
        raise ValueError(result.stderr.strip() or "Git command failed")
    return result.stdout


def add(db, path):
    """Track the clone `path` belongs to. Returns the clone."""
    clone = capture.clone_of(path)
    if not clone:
        raise ValueError(f"not a Git repository: {path}")
    db.execute(
        "INSERT INTO repositories(clone, added) VALUES (?, ?) ON CONFLICT(clone) DO NOTHING",
        (clone, store.now()),
    )
    # The baseline is taken here, so no commit made before the first scan is lost.
    if db.execute("SELECT scanned FROM repositories WHERE clone = ?", (clone,)).fetchone()[0] is None:
        scan_one(db, clone, None)
    return clone


def remove(db, path):
    """Stop tracking the clone `path` belongs to; its recorded commits stay."""
    # A clone that is gone is named by the path it was added under.
    clone = capture.clone_of(path) or str(Path(path).resolve())
    db.execute("DELETE FROM repository_heads WHERE clone = ?", (clone,))
    if not db.execute("DELETE FROM repositories WHERE clone = ?", (clone,)).rowcount:
        raise ValueError(f"repository is not tracked: {path}")
    return clone


def listing(db):
    rows = db.execute("SELECT clone, added, scanned FROM repositories ORDER BY clone")
    return {"repositories": [dict(row) for row in rows]}


def branches(clone):
    """The local branches of a clone and the commit each points at."""
    out = git(clone, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads")
    heads = {}
    for line in out.splitlines():
        head, _, ref = line.partition(" ")
        heads[ref.removeprefix("refs/heads/")] = head
    return heads


def checkouts(clone):
    """The worktree, by branch, that has each branch checked out."""
    where = {}
    for block in git(clone, "worktree", "list", "--porcelain").split("\n\n"):
        path = branch = None
        for line in block.splitlines():
            if line.startswith("worktree "):
                path = line.removeprefix("worktree ")
            elif line.startswith("branch refs/heads/"):
                branch = line.removeprefix("branch refs/heads/")
        if path and branch and os.path.isdir(path):
            where[branch] = os.path.realpath(path)
    return where


def new_commits(clone, heads, seen):
    """Commits reachable from `heads` and from none of `seen`, oldest first,
    from one Git process. Each has its parents, to attribute it to a branch."""

    def log(excluded):
        return git(
            clone, "log", "--topo-order", "--reverse", FORMAT, *heads,
            *("^" + sha for sha in excluded), "--",
        )

    try:
        out = log(seen)
    except ValueError:
        # A head the previous scan saw may be gone from the clone.
        out = log([s for s in seen if capture.probe(clone, "rev-parse", "--verify",
                                                    "--quiet", s + "^{commit}")])
    commits = []
    for line in out.splitlines():
        sha, stamp, committer, parents, subject = line.split("\t", 4)
        commits.append(dict(hash=sha, time=int(stamp), committer=committer,
                            parents=parents.split(), subject=subject))
    return commits


def by_branch(commits, heads, moved):
    """Each new commit under the first moved branch, in name order, that
    reaches it; (branch, commit) pairs, a branch's commits oldest first."""
    found = {c["hash"]: c for c in commits}
    order = {c["hash"]: i for i, c in enumerate(commits)}
    taken, pairs = set(), []
    for branch in sorted(moved):
        mine, todo = [], [heads[branch]]
        while todo:
            sha = todo.pop()
            if sha in taken or sha not in found:
                continue
            taken.add(sha)
            mine.append(found[sha])
            todo.extend(found[sha]["parents"])
        pairs += [(branch, c) for c in sorted(mine, key=lambda c: order[c["hash"]])]
    return pairs


def record(db, clone, commits):
    """Record commits not yet in the ledger; the number recorded."""
    if not commits:
        return 0
    payload = json.dumps(commits)
    recorded = db.execute(RECORD_COMMITS, (payload, clone)).rowcount
    for path in {c["repo"] for c in commits}:
        capture.record_clone(db, path, clone)
    return recorded


def previous_heads(db, clone):
    """The heads the previous scan saw in `clone`."""
    return dict(db.execute("SELECT branch, head FROM repository_heads WHERE clone = ?", (clone,)))


def moved_since(heads, previous):
    return [b for b in heads if previous.get(b) != heads[b]]


def read_git(clone, scanned, previous):
    """Run the Git processes of one clone's scan, which touch no database, so
    clones can be read at the same time. Its branch heads are read with one
    Git process; when none moved since the previous scan, that is the only
    one. Returns the heads, the worktree by branch and the new commits."""
    heads = branches(clone)
    if scanned is not None and heads == previous:
        return heads, {}, []
    where = checkouts(clone)
    moved = moved_since(heads, previous) if scanned is not None else []
    found = new_commits(clone, sorted({heads[b] for b in moved}), sorted(set(previous.values()))) if moved else []
    return heads, where, found


def apply_read(db, clone, scanned, previous, read):
    """Record what `read` found in `clone`; only the thread that owns the
    database runs it."""
    heads, where, found = read
    if scanned is not None and heads == previous:
        db.execute("UPDATE repositories SET scanned = ? WHERE clone = ?", (store.now(), clone))
        return dict(clone=clone, baseline=False, recorded=0, error=None)
    commits = []
    # Know each worktree's clone while it exists, for commits recorded after it is gone.
    for path in set(where.values()):
        capture.record_clone(db, path, clone)
    if scanned is not None:
        for branch, commit in by_branch(found, heads, moved_since(heads, previous)):
            if len(commit["parents"]) > 1 and commit["committer"] == GITHUB_COMMITTER:
                continue
            commits.append(dict(hash=commit["hash"], time=commit["time"], subject=commit["subject"],
                                branch=branch, repo=where.get(branch, clone)))
    recorded = record(db, clone, commits)
    db.execute("DELETE FROM repository_heads WHERE clone = ?", (clone,))
    db.executemany(
        "INSERT INTO repository_heads(clone, branch, head) VALUES (?, ?, ?)",
        [(clone, branch, head) for branch, head in heads.items()],
    )
    db.execute("UPDATE repositories SET scanned = ? WHERE clone = ?", (store.now(), clone))
    return dict(clone=clone, baseline=scanned is None, recorded=recorded, error=None)


def scan_one(db, clone, scanned):
    """Scan one clone."""
    previous = previous_heads(db, clone)
    return apply_read(db, clone, scanned, previous, read_git(clone, scanned, previous))


def read_all(jobs):
    """Read every (clone, scanned, previous) job, MAX_PARALLEL at a time; the
    result of each, or the error that stopped it, in the order of the jobs."""

    def read(job):
        try:
            return read_git(*job)
        except (ValueError, OSError, subprocess.TimeoutExpired) as exc:
            return exc

    with ThreadPoolExecutor(max_workers=MAX_PARALLEL) as pool:
        return list(pool.map(read, jobs))


def scan(db, only=None):
    """Scan every tracked repository, or the clone of `only`.

    A repository that cannot be read is reported and does not stop the rest.
    The Git processes run in parallel; the database is written one clone at a
    time, in the order the repositories are tracked.
    """
    rows = db.execute("SELECT clone, scanned FROM repositories ORDER BY clone").fetchall()
    if only is not None:
        # A tracked clone's own path needs no Git process to be recognised.
        clone = str(Path(only).resolve())
        if clone not in {r["clone"] for r in rows}:
            clone = capture.clone_of(only)
        rows = [r for r in rows if r["clone"] == clone]
        if not rows:
            raise ValueError(f"repository is not tracked: {only}")
    previous = [previous_heads(db, row["clone"]) for row in rows]
    reads = read_all([(row["clone"], row["scanned"], before) for row, before in zip(rows, previous)])
    results = []
    for row, before, read in zip(rows, previous, reads):
        try:
            # A savepoint keeps a failed scan from leaving half of itself.
            db.execute("SAVEPOINT scan")
            if isinstance(read, Exception):
                raise read
            results.append(apply_read(db, row["clone"], row["scanned"], before, read))
            db.execute("RELEASE scan")
        except (ValueError, OSError, subprocess.TimeoutExpired) as exc:
            db.execute("ROLLBACK TO scan")
            db.execute("RELEASE scan")
            results.append(dict(clone=row["clone"], baseline=False, recorded=0, error=str(exc)))
    return results


def scan_problems(results):
    return [
        dict(item=None, kind="scan", detail=f"cannot scan {r['clone']}: {r['error']}")
        for r in results
        if r["error"]
    ]


def sync(db, only=None):
    results = scan(db, only)
    return dict(repositories=results, recorded=sum(r["recorded"] for r in results))


def set_fact(db, key, value, source, observed):
    for name, text in (("key", key), ("source", source)):
        if not text.strip():
            raise ValueError(f"fact {name} is empty")
    db.execute(
        """INSERT INTO facts("key", source, value, observed, set_at) VALUES (?, ?, ?, ?, ?)
        ON CONFLICT("key", source) DO UPDATE SET value = excluded.value,
            observed = excluded.observed,
            set_at = CASE WHEN facts.value = excluded.value AND facts.observed = excluded.observed
                THEN facts.set_at ELSE excluded.set_at END""",
        (key, source, value, int(observed), store.now()),
    )


def unset_fact(db, key, source):
    cursor = db.execute('DELETE FROM facts WHERE "key" = ? AND source = ?', (key, source))
    if not cursor.rowcount:
        raise ValueError(f"no fact {key} from {source}")


def facts(db, key=None, drift_only=False):
    """The facts by key, each with every source; `drift_only` keeps the keys
    whose sources do not all give the same value."""
    found = {}
    rows = db.execute(
        """SELECT "key", source, value, observed, set_at FROM facts
        WHERE ?1 IS NULL OR "key" = ?1 ORDER BY "key", source""",
        (key,),
    )
    for row in rows:
        entry = found.setdefault(row["key"], dict(key=row["key"], drift=False, sources=[]))
        entry["sources"].append(
            dict(
                source=row["source"],
                value=row["value"],
                observed=bool(row["observed"]),
                set=row["set_at"],
            )
        )
    for entry in found.values():
        entry["drift"] = len({s["value"] for s in entry["sources"]}) > 1
    return [e for e in found.values() if e["drift"] or not drift_only]


def print_fact(entry):
    print(entry["key"] + (" (drift)" if entry["drift"] else ""))
    for source in entry["sources"]:
        kind = "observed" if source["observed"] else "declared"
        print(f"  {source['source']} ({kind}): {source['value']} (set {source['set']})")
