"""Durable local queue for commit observations made by the Git hook."""

import migrations

import argparse
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import time
from datetime import datetime, timezone


def git(repo, *args, optional=False):
    result = subprocess.run(["git", "-C", str(repo), *args], capture_output=True,
                            text=True, timeout=10)
    if result.returncode and not (optional and result.returncode == 1):
        raise ValueError(result.stderr.strip() or "Git command failed")
    return result.stdout.rstrip("\n")


def probe(repo, *args):
    """Run a Git question whose failure is an answer: "" when it fails."""
    try:
        return git(repo, *args)
    except (ValueError, OSError, subprocess.TimeoutExpired):
        return ""


def clone_of(repo):
    """The clone a checkout belongs to: the directory holding Git's common
    directory, the same for a clone and every worktree made from it. A bare
    repository is its own clone. "" when the checkout is gone."""
    common = probe(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
    if not common:
        return ""
    common = Path(common)
    return str(common.parent if common.name == ".git" else common)


def setup(repo, directory, preview):
    hooks = Path(__file__).resolve().parent / "hooks"
    previous = git(repo, "config", "--get", "core.hooksPath", optional=True)
    common = Path(git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
    old_hooks = common / "hooks"
    if previous and Path(previous) != hooks:
        raise ValueError("repository already has a hooks path")
    if not previous and old_hooks.is_dir() and any(
        p.is_file() and os.access(p, os.X_OK) and not p.name.endswith(".sample")
        for p in old_hooks.iterdir()
    ):
        raise ValueError("repository already has active hooks")
    current = git(repo, "config", "--get", "planar.ledgerDirectory", optional=True)
    if current and Path(current) != directory:
        raise ValueError("repository already records to a different ledger")
    if not preview:
        directory.mkdir(parents=True, exist_ok=True, mode=0o700)
        git(repo, "config", "--local", "planar.ledgerDirectory", str(directory))
        git(repo, "config", "--local", "core.hooksPath", str(hooks))
    return f"{repo} -> {directory}"


def enqueue(repo, directory=None):
    directory = directory or git(repo, "config", "--get", "planar.ledgerDirectory")
    if not Path(directory).is_absolute():
        raise ValueError("ledger directory must be absolute")
    queue = Path(directory) / "pending"
    queue.mkdir(parents=True, exist_ok=True, mode=0o700)
    # Resolve HEAD once. Read its subject by immutable ID.
    commit = git(repo, "rev-parse", "HEAD")
    branch = git(repo, "branch", "--show-current")
    row = dict(repo=git(repo, "rev-parse", "--show-toplevel"), clone=clone_of(repo), commit_hash=commit,
               branch=branch or None, summary=git(repo, "show", "-s", "--format=%s", commit),
               time=datetime.now(timezone.utc).isoformat(timespec="seconds").replace("+00:00", "Z"))
    with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=queue,
                                     prefix=f"{time.time_ns():020}-", delete=False) as stream:
        json.dump(row, stream)
        stream.flush()
        os.fsync(stream.fileno())
    source = Path(stream.name)
    source.rename(source.with_suffix(".json"))


def record_clone(con, path, clone):
    con.execute("""INSERT INTO clones(path, clone) VALUES (?, ?)
        ON CONFLICT(path) DO UPDATE SET clone=excluded.clone""", (path, clone))


def drain(directory, database=None):
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    con = sqlite3.connect(database or directory / "ledger.db", timeout=10)
    try:
        con.execute("PRAGMA foreign_keys=ON")
        con.execute("BEGIN IMMEDIATE")
        migrations.apply(con)
        con.commit()
        for path in sorted((directory / "pending").glob("*.json")):
            try:
                row = json.loads(path.read_text(encoding="utf-8"))
            except FileNotFoundError:
                continue  # A concurrent reader already committed this receipt.
            with con:
                con.execute("""INSERT INTO captured_commits(repo, commit_hash, branch, summary, time)
                    VALUES (:repo, :commit_hash, :branch, :summary, :time)
                    ON CONFLICT(repo, commit_hash) DO NOTHING""", row)
                if row.get("clone"):  # A receipt from before the clone was kept has none.
                    record_clone(con, row["repo"], row["clone"])
            path.unlink(missing_ok=True)
        con.row_factory = sqlite3.Row
        return [dict(row) for row in con.execute(
            "SELECT * FROM captured_commits ORDER BY time, rowid")]
    finally:
        con.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    hook = commands.add_parser("setup-hooks")
    hook.add_argument("--repo", type=Path, required=True)
    hook.add_argument("--directory", type=Path, required=True)
    hook.add_argument("--dry-run", action="store_true")
    commands.add_parser("enqueue")
    read = commands.add_parser("commits")
    read.add_argument("--directory", type=Path, required=True)
    args = parser.parse_args()
    try:
        if args.command == "setup-hooks":
            print(setup(args.repo.resolve(), args.directory.resolve(), args.dry_run))
        elif args.command == "enqueue":
            enqueue(Path.cwd())
        else:
            print(json.dumps(drain(args.directory.resolve()), indent=2))
    except (ValueError, OSError, sqlite3.Error, subprocess.TimeoutExpired) as exc:
        parser.exit(1, f"capture: {exc}\n")


if __name__ == "__main__":
    main()
