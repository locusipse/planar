"""Tracked repositories, the scan of their local Git history, and facts."""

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


def new_commits(clone, head, seen):
    """Commits reachable from `head` and from none of `seen`, oldest first."""

    def log(excluded):
        return git(
            clone, "log", "--topo-order", "--reverse", FORMAT, head,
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
                            merge=len(parents.split()) > 1, subject=subject))
    return commits


def record(db, clone, commits):
    """Record commits not yet in the ledger; the number recorded."""
    if not commits:
        return 0
    payload = json.dumps(commits)
    recorded = db.execute(RECORD_COMMITS, (payload, clone)).rowcount
    for path in {c["repo"] for c in commits}:
        capture.record_clone(db, path, clone)
    return recorded


def scan_one(db, clone, scanned):
    heads = branches(clone)
    previous = dict(db.execute("SELECT branch, head FROM repository_heads WHERE clone = ?", (clone,)))
    commits = []
    where = checkouts(clone)
    # Know each worktree's clone while it exists, for commits recorded after it is gone.
    for path in set(where.values()):
        capture.record_clone(db, path, clone)
    if scanned is not None:
        seen, known = list(set(previous.values())), set()
        for branch in sorted(heads):
            if previous.get(branch) == heads[branch]:
                continue
            for commit in new_commits(clone, heads[branch], seen):
                if commit["hash"] in known or (commit["merge"] and commit["committer"] == GITHUB_COMMITTER):
                    continue
                known.add(commit["hash"])
                commits.append(dict(commit, branch=branch, repo=where.get(branch, clone)))
    recorded = record(db, clone, commits)
    db.execute("DELETE FROM repository_heads WHERE clone = ?", (clone,))
    db.executemany(
        "INSERT INTO repository_heads(clone, branch, head) VALUES (?, ?, ?)",
        [(clone, branch, head) for branch, head in heads.items()],
    )
    db.execute("UPDATE repositories SET scanned = ? WHERE clone = ?", (store.now(), clone))
    return dict(clone=clone, baseline=scanned is None, recorded=recorded, error=None)


def scan(db, only=None):
    """Scan every tracked repository, or the clone of `only`.

    A repository that cannot be read is reported and does not stop the rest.
    """
    rows = db.execute("SELECT clone, scanned FROM repositories ORDER BY clone").fetchall()
    if only is not None:
        clone = capture.clone_of(only)
        rows = [r for r in rows if r["clone"] == clone]
        if not rows:
            raise ValueError(f"repository is not tracked: {only}")
    results = []
    for row in rows:
        try:
            # A savepoint keeps a failed scan from leaving half of itself.
            db.execute("SAVEPOINT scan")
            results.append(scan_one(db, row["clone"], row["scanned"]))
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
