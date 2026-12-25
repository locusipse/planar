"""The scenarios of repository tracking, the scan and facts. `test_observe.py`
runs them; this module holds no tests of its own."""

from datetime import datetime, timezone
import json
import os
from pathlib import Path
import stat
import subprocess
import tempfile


def git(repo, *args, committer="test@example.invalid"):
    env = {
        **os.environ,
        "GIT_AUTHOR_NAME": "Test",
        "GIT_AUTHOR_EMAIL": "test@example.invalid",
        "GIT_COMMITTER_NAME": "Test",
        "GIT_COMMITTER_EMAIL": committer,
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_CONFIG_SYSTEM": os.devnull,
    }
    out = subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True,
                         env=env, check=True)
    return out.stdout.strip()


class ObserveCases:
    """Mixin for a unittest.TestCase that defines `run_cli(*args, fail=False)`:
    the program's `--json` output parsed (stderr when it must fail), and `env`."""

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.repo = self.root / "clone"
        self.repo.mkdir()
        git(self.repo, "init", "-q", "-b", "main")
        git(self.repo, "commit", "-q", "--allow-empty", "-m", "first")

    def commit(self, subject, repo=None, **kwargs):
        repo = repo or self.repo
        git(repo, "commit", "-q", "--allow-empty", "-m", subject, **kwargs)
        return git(repo, "rev-parse", "HEAD")

    def unclaimed(self):
        return self.run_cli("orient", "--offline")["unclaimed_commits"]

    def tracked(self):
        self.assertEqual(self.run_cli("repo", "add", self.repo), str(self.repo))

    def test_repo_add_list_remove(self):
        self.tracked()
        self.tracked()
        (row,) = self.run_cli("repo", "list")["repositories"]
        self.assertEqual(row["clone"], str(self.repo))
        # A subdirectory names the same clone.
        (self.repo / "sub").mkdir()
        self.assertEqual(self.run_cli("repo", "add", self.repo / "sub"), str(self.repo))
        self.assertEqual(self.run_cli("repo", "remove", self.repo), str(self.repo))
        self.assertEqual(self.run_cli("repo", "list")["repositories"], [])
        self.run_cli("repo", "remove", self.repo, fail=True)
        self.run_cli("repo", "add", self.root, fail=True)

    def test_repo_add_takes_the_baseline(self):
        self.tracked()
        (row,) = self.run_cli("repo", "list")["repositories"]
        self.assertIsNotNone(row["scanned"])
        self.assertEqual(self.unclaimed(), [])
        # A commit made between add and the first sync is not lost.
        sha = self.commit("between add and sync")
        first = self.run_cli("sync")
        self.assertEqual(first["recorded"], 1)
        self.assertFalse(first["repositories"][0]["baseline"])
        self.assertEqual([e["commit_hash"] for e in self.unclaimed()], [sha])
        # Adding again keeps the baseline: nothing is skipped or repeated.
        self.tracked()
        self.assertEqual(self.run_cli("sync")["recorded"], 0)

    def test_a_new_commit_is_recorded_once_with_its_details(self):
        self.tracked()
        self.run_cli("sync")
        sha = self.commit("second\n\nbody")
        self.assertEqual(self.run_cli("sync")["recorded"], 1)
        self.assertEqual(self.run_cli("sync")["recorded"], 0)
        self.assertEqual(len(self.unclaimed()), 1)
        (event,) = self.unclaimed()
        self.assertEqual(
            (event["commit_hash"], event["repo"], event["branch"], event["summary"], event["actor"]),
            (sha, str(self.repo), "main", "second", "unclaimed"),
        )
        stamp = int(git(self.repo, "log", "-1", "--format=%ct"))
        self.assertEqual(
            event["time"],
            datetime.fromtimestamp(stamp, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        )

    def test_commits_are_recorded_oldest_first_and_unmoved_branches_are_skipped(self):
        self.tracked()
        git(self.repo, "branch", "idle")
        self.run_cli("sync")
        shas = [self.commit(name) for name in ("a", "b", "c")]
        self.run_cli("sync")
        got = sorted(self.unclaimed(), key=lambda e: e["id"])
        self.assertEqual([e["commit_hash"] for e in got], shas)
        self.assertEqual({e["branch"] for e in got}, {"main"})

    def test_orient_scans_and_a_second_orient_records_nothing_more(self):
        self.tracked()
        self.run_cli("sync")
        self.commit("by orient")
        self.assertEqual([e["summary"] for e in self.unclaimed()], ["by orient"])
        self.assertEqual([e["summary"] for e in self.unclaimed()], ["by orient"])

    def test_a_commit_the_hook_or_record_commit_recorded_is_not_recorded_again(self):
        self.tracked()
        self.run_cli("sync")
        sha = self.commit("hooked")
        self.run_cli("record-commit", "--repo", self.repo, "--commit", sha, "--branch", "main",
                     "--subject", "hooked")
        self.assertEqual(self.run_cli("sync")["recorded"], 0)
        self.assertEqual(len(self.unclaimed()), 1)

    def test_a_commit_the_scan_recorded_is_not_recorded_by_the_hook(self):
        self.tracked()
        self.run_cli("sync")
        sha = self.commit("scanned first")
        self.run_cli("sync")
        self.run_cli("record-commit", "--repo", self.repo, "--commit", sha, "--branch", "main",
                     "--subject", "scanned first")
        self.assertEqual(len(self.unclaimed()), 1)

    def test_a_receipt_ingested_after_the_scan_recorded_the_commit_leaves_one_record(self):
        self.tracked()
        self.run_cli("setup-hooks", "--repo", self.repo)
        tree = self.root / "tree"
        git(self.repo, "worktree", "add", "-q", "-b", "side", str(tree))
        self.run_cli("sync")
        sha = self.commit("made in a worktree", tree)
        receipts = list((self.directory / "pending").glob("*.json"))
        self.assertEqual(len(receipts), 1)
        payload = receipts[0].read_bytes()
        receipts[0].unlink()
        # The branch is now checked out in no worktree, so the scan records the
        # commit under the clone, before the hook's receipt is ingested.
        git(self.repo, "worktree", "remove", "--force", str(tree))
        self.run_cli("sync")
        (event,) = self.unclaimed()
        self.assertEqual((event["commit_hash"], event["repo"]), (sha, str(self.repo)))
        receipts[0].write_bytes(payload)
        (event,) = self.unclaimed()
        self.assertEqual(event["repo"], str(self.repo))
        self.assertFalse(receipts[0].exists())
        self.assertEqual(self.run_cli("sync")["recorded"], 0)

    def test_record_commit_from_a_worktree_after_the_scan_leaves_one_record(self):
        self.tracked()
        tree = self.root / "tree"
        git(self.repo, "worktree", "add", "-q", "-b", "side", str(tree))
        self.run_cli("sync")
        sha = self.commit("made in a worktree", tree)
        git(self.repo, "worktree", "remove", "--force", str(tree))
        self.run_cli("sync")
        # record-commit names the worktree path; its clone is the one scanned.
        self.run_cli("record-commit", "--repo", tree, "--commit", sha, "--branch", "side",
                     "--subject", "made in a worktree")
        self.assertEqual(len(self.unclaimed()), 1)

    def test_a_hook_receipt_and_a_scan_leave_one_record(self):
        self.tracked()
        self.run_cli("sync")
        self.run_cli("setup-hooks", "--repo", self.repo)
        self.commit("hook and scan")
        self.run_cli("sync")
        self.assertEqual([e["summary"] for e in self.unclaimed()], ["hook and scan"])

    def test_a_merge_commit_made_by_github_is_skipped(self):
        self.tracked()
        self.run_cli("sync")
        git(self.repo, "checkout", "-q", "-b", "topic")
        work = self.commit("work on the topic")
        git(self.repo, "checkout", "-q", "main")
        git(self.repo, "merge", "-q", "--no-ff", "-m", "Merge pull request", "topic",
            committer="noreply@github.com")
        merge = git(self.repo, "rev-parse", "HEAD")
        self.assertEqual(len(git(self.repo, "rev-list", "--parents", "-1", merge).split()), 3)
        self.assertEqual(self.run_cli("sync")["recorded"], 1)
        self.assertEqual([e["commit_hash"] for e in self.unclaimed()], [work])

    def test_a_single_parent_commit_by_github_is_recorded(self):
        self.tracked()
        self.run_cli("sync")
        sha = self.commit("edited in the web editor", committer="noreply@github.com")
        self.assertEqual(self.run_cli("sync")["recorded"], 1)
        self.assertEqual([e["commit_hash"] for e in self.unclaimed()], [sha])

    def test_the_worktree_that_has_the_branch_checked_out_is_recorded(self):
        self.tracked()
        tree = self.root / "tree"
        git(self.repo, "worktree", "add", "-q", "-b", "feature", str(tree))
        self.run_cli("sync")
        self.commit("in the tree", tree)
        self.run_cli("sync")
        (event,) = self.unclaimed()
        self.assertEqual((event["repo"], event["branch"]), (str(tree), "feature"))
        # Attributing from the clone finds a commit made in a worktree.
        self.run_cli("new", "Item", "--next", "go")
        self.run_cli("attribute", "1", event["commit_hash"], "--repo", self.repo, "--actor", "claude")

    def test_a_branch_without_a_checkout_is_recorded_under_the_clone(self):
        self.tracked()
        git(self.repo, "branch", "side")
        self.run_cli("sync")
        git(self.repo, "checkout", "-q", "side")
        sha = self.commit("on side")
        git(self.repo, "checkout", "-q", "main")
        self.run_cli("sync")
        (event,) = self.unclaimed()
        self.assertEqual((event["commit_hash"], event["repo"], event["branch"]), (sha, str(self.repo), "side"))

    def test_a_new_branch_records_only_its_own_commits(self):
        self.tracked()
        self.run_cli("sync")
        git(self.repo, "checkout", "-q", "-b", "topic")
        sha = self.commit("on topic")
        self.run_cli("sync")
        (event,) = self.unclaimed()
        self.assertEqual((event["commit_hash"], event["branch"]), (sha, "topic"))

    def test_sync_one_repository_and_an_untracked_one(self):
        self.tracked()
        other = self.root / "other"
        other.mkdir()
        git(other, "init", "-q", "-b", "main")
        self.run_cli("sync", "--repo", other, fail=True)
        self.assertEqual(len(self.run_cli("sync", "--repo", self.repo)["repositories"]), 1)

    def count_git(self):
        """Put a `git` first on PATH that logs each invocation; the log's path."""
        fake = self.root / "git-bin"
        fake.mkdir(exist_ok=True)
        log = self.root / "git-calls.log"
        log.write_text("")
        real = subprocess.run(["which", "git"], capture_output=True, text=True, check=True).stdout.strip()
        wrapper = fake / "git"
        wrapper.write_text(f"#!/bin/sh\necho \"$*\" >> '{log}'\nexec '{real}' \"$@\"\n")
        wrapper.chmod(wrapper.stat().st_mode | stat.S_IXUSR)
        self.env["PATH"] = f"{fake}{os.pathsep}{os.environ['PATH']}"
        return log

    def calls(self, log):
        calls = log.read_text().splitlines()
        log.write_text("")
        return calls

    def test_a_scan_of_an_unchanged_repository_runs_one_git_process(self):
        git(self.repo, "branch", "idle")
        tree = self.root / "tree"
        git(self.repo, "worktree", "add", "-q", "-b", "feature", str(tree))
        self.tracked()
        self.run_cli("sync")
        log = self.count_git()
        self.assertEqual(self.run_cli("sync")["recorded"], 0)
        (call,) = self.calls(log)
        self.assertIn("for-each-ref", call)
        # So does a scan by orient, and one of the clone alone; the scan that
        # orient does not run costs none.
        self.run_cli("orient", "--offline")
        self.assertEqual(len(self.calls(log)), 1)
        self.run_cli("sync", "--repo", self.repo)
        self.assertEqual(len(self.calls(log)), 1)
        self.run_cli("orient", "--offline", "--no-scan")
        self.assertEqual(self.calls(log), [])

    def test_a_scan_of_a_moved_repository_batches_its_git_processes(self):
        self.tracked()
        self.run_cli("sync")
        git(self.repo, "checkout", "-q", "-b", "a")
        first = self.commit("on a")
        git(self.repo, "checkout", "-q", "-b", "b")
        second = self.commit("on b")
        git(self.repo, "checkout", "-q", "main")
        git(self.repo, "checkout", "-q", "-b", "c")
        third = self.commit("on c")
        git(self.repo, "checkout", "-q", "main")
        log = self.count_git()
        self.assertEqual(self.run_cli("sync")["recorded"], 3)
        # The refs, the worktrees and one log of every moved branch.
        self.assertEqual([c.split()[2] for c in self.calls(log)], ["for-each-ref", "worktree", "log"])
        got = sorted(self.unclaimed(), key=lambda e: e["id"])
        # A commit is under the first branch, by name, that reaches it.
        self.assertEqual([(e["commit_hash"], e["branch"]) for e in got],
                         [(first, "a"), (second, "b"), (third, "c")])

    def track_clones(self, count):
        """Track `count` more clones, named so that they sort in this order."""
        clones = []
        for i in range(count):
            clone = self.root / f"many-{i:02}"
            clone.mkdir()
            git(clone, "init", "-q", "-b", "main")
            git(clone, "commit", "-q", "--allow-empty", "-m", f"first in {i}")
            self.assertEqual(self.run_cli("repo", "add", clone), str(clone))
            clones.append(clone)
        return clones

    def slow_git(self):
        """Put a `git` first on PATH that waits a moment and logs how many of
        its processes are running when it starts; the log's path."""
        fake = self.root / "slow-git-bin"
        fake.mkdir(exist_ok=True)
        running = self.root / "slow-git-running"
        running.mkdir(exist_ok=True)
        log = self.root / "slow-git.log"
        log.write_text("")
        real = subprocess.run(["which", "git"], capture_output=True, text=True, check=True).stdout.strip()
        wrapper = fake / "git"
        wrapper.write_text(
            f"#!/bin/sh\n: > '{running}/'$$\nls '{running}' | wc -l >> '{log}'\nsleep 0.2\n"
            f"rm -f '{running}/'$$\nexec '{real}' \"$@\"\n"
        )
        wrapper.chmod(wrapper.stat().st_mode | stat.S_IXUSR)
        self.env["PATH"] = f"{fake}{os.pathsep}{os.environ['PATH']}"
        return log

    def most_at_once(self, log):
        return max(int(line) for line in log.read_text().split())

    def test_a_scan_runs_several_git_processes_at_once(self):
        self.track_clones(4)
        log = self.slow_git()
        self.assertEqual(self.run_cli("sync")["recorded"], 0)
        self.assertGreaterEqual(self.most_at_once(log), 2)
        self.assertLessEqual(self.most_at_once(log), 8)

    def test_a_scan_runs_at_most_eight_git_processes_at_once(self):
        self.track_clones(12)
        log = self.slow_git()
        self.assertEqual(self.run_cli("sync")["recorded"], 0)
        self.assertEqual(len(log.read_text().split()), 12)
        self.assertGreaterEqual(self.most_at_once(log), 2)
        self.assertLessEqual(self.most_at_once(log), 8)

    def test_repositories_that_moved_together_are_recorded_in_the_order_they_are_tracked(self):
        clones = self.track_clones(5)
        # The newest commit is in the first clone tracked: the order of the
        # events is the order of tracking, not of the commits or of the reads.
        expected = []
        for clone in reversed(clones):
            git(clone, "checkout", "-q", "-b", "side")
            expected.append((str(clone), self.commit("one", clone), "side"))
            expected.append((str(clone), self.commit("two", clone), "side"))
        self.assertEqual(self.run_cli("sync")["recorded"], 10)
        got = sorted(self.unclaimed(), key=lambda e: e["id"])
        self.assertEqual([(e["repo"], e["commit_hash"], e["branch"]) for e in got],
                         sorted(expected, key=lambda e: e[0]))
        self.assertEqual(self.run_cli("sync")["recorded"], 0)

    def test_a_repository_whose_git_fails_is_reported_and_the_others_are_scanned(self):
        clones = self.track_clones(4)
        shas = [self.commit("moved", clone) for clone in clones]
        subprocess.run(["rm", "-rf", str(clones[1] / ".git")], check=True)
        sync = self.run_cli("sync")
        self.assertEqual(sync["recorded"], 3)
        errors = {r["clone"]: r["error"] for r in sync["repositories"]}
        self.assertEqual({c for c, e in errors.items() if e}, {str(clones[1])})
        self.assertEqual(sorted(e["commit_hash"] for e in self.unclaimed()),
                         sorted(sha for i, sha in enumerate(shas) if i != 1))

    def test_a_scan_goes_on_after_a_head_it_saw_is_gone(self):
        self.tracked()
        self.commit("replaced")
        self.run_cli("sync")
        git(self.repo, "commit", "-q", "--allow-empty", "--amend", "-m", "amended")
        git(self.repo, "reflog", "expire", "--expire=now", "--all")
        git(self.repo, "gc", "-q", "--prune=now")
        sync = self.run_cli("sync")
        self.assertIsNone(sync["repositories"][0]["error"])
        self.assertIn("amended", [e["summary"] for e in self.unclaimed()])

    def test_a_deleted_branch_is_forgotten(self):
        git(self.repo, "checkout", "-q", "-b", "topic")
        sha = self.commit("on topic")
        git(self.repo, "checkout", "-q", "main")
        self.tracked()
        git(self.repo, "branch", "-q", "-D", "topic")
        self.run_cli("sync")
        # Made again, it is a new branch: what only it reaches is recorded.
        git(self.repo, "branch", "topic", sha)
        self.assertEqual(self.run_cli("sync")["recorded"], 1)

    def test_a_clone_that_is_gone_can_be_removed(self):
        self.tracked()
        subprocess.run(["rm", "-rf", str(self.repo)], check=True)
        self.assertEqual(self.run_cli("repo", "remove", self.repo), str(self.repo))
        self.assertEqual(self.run_cli("repo", "list")["repositories"], [])

    def test_orient_reports_pull_requests_that_are_over(self):
        fake = self.root / "bin"
        fake.mkdir()
        gh = fake / "gh"
        # "$3" is the pull request of `gh pr view`.
        gh.write_text('#!/bin/sh\n[ "$1" = auth ] && exit 0\n'
                      'case "$3" in */1) echo MERGED ;; */2) echo CLOSED ;; *) echo OPEN ;; esac\n')
        gh.chmod(gh.stat().st_mode | stat.S_IXUSR)
        self.env["PATH"] = f"{fake}{os.pathsep}{os.environ['PATH']}"
        url = "https://github.com/example/repo/pull/"
        self.run_cli("new", "Item", "--next", "go", "--pr", url + "1", "--pr", url + "2", "--pr", url + "3")
        result = self.run_cli("orient")
        self.assertTrue(result["pr_check"])
        self.assertEqual([(p["item"], p["kind"]) for p in result["problems"]],
                         [(1, "pr-merged"), (1, "pr-closed")])

    def test_orient_without_a_scan_records_nothing_for_a_moved_branch(self):
        self.tracked()
        self.run_cli("sync")
        sha = self.commit("moved")
        self.assertEqual(self.run_cli("orient", "--offline", "--no-scan")["unclaimed_commits"], [])
        self.assertEqual(self.run_cli("orient", "--offline", "--no-scan")["problems"], [])
        self.assertEqual(self.run_cli("sync")["recorded"], 1)
        self.assertEqual([e["commit_hash"] for e in self.unclaimed()], [sha])

    def test_orient_without_a_scan_still_ingests_hook_receipts(self):
        self.tracked()
        self.run_cli("setup-hooks", "--repo", self.repo)
        self.run_cli("sync")
        sha = self.commit("hooked")
        self.assertEqual(len(list((self.directory / "pending").glob("*.json"))), 1)
        got = self.run_cli("orient", "--offline", "--no-scan")["unclaimed_commits"]
        self.assertEqual([e["commit_hash"] for e in got], [sha])
        self.assertEqual(list((self.directory / "pending").glob("*.json")), [])
        self.assertEqual(self.run_cli("sync")["recorded"], 0)

    def test_a_missing_clone_is_a_problem_and_does_not_stop_orient(self):
        other = self.root / "other"
        other.mkdir()
        git(other, "init", "-q", "-b", "main")
        git(other, "commit", "-q", "--allow-empty", "-m", "x")
        self.run_cli("repo", "add", other)
        self.tracked()
        self.run_cli("sync")
        self.commit("still seen")
        subprocess.run(["rm", "-rf", str(other)], check=True)
        result = self.run_cli("orient", "--offline")
        self.assertEqual([e["summary"] for e in result["unclaimed_commits"]], ["still seen"])
        (problem,) = [p for p in result["problems"] if p["kind"] == "scan"]
        self.assertIn(str(other), problem["detail"])

    def test_orient_offline_scans_and_asks_nobody(self):
        marker = self.root / "gh-was-called"
        fake = self.root / "bin"
        fake.mkdir()
        gh = fake / "gh"
        gh.write_text(f"#!/bin/sh\ntouch '{marker}'\nexit 1\n")
        gh.chmod(gh.stat().st_mode | stat.S_IXUSR)
        self.env["PATH"] = f"{fake}{os.pathsep}{os.environ['PATH']}"
        self.tracked()
        self.run_cli("sync")
        self.commit("offline")
        self.assertEqual([e["summary"] for e in self.unclaimed()], ["offline"])
        self.assertFalse(marker.exists())

    def test_facts_set_replace_unset_and_drift(self):
        self.run_cli("fact", "set", "repo/x/visibility", "private", "--source", "settings.toml")
        (entry,) = self.run_cli("facts")["facts"]
        self.assertFalse(entry["drift"])
        self.assertEqual(self.run_cli("facts", "--drift")["facts"], [])
        self.run_cli("fact", "set", "repo/x/visibility", "public", "--source", "github", "--observed")
        self.run_cli("fact", "set", "repo/x/default", "main", "--source", "github", "--observed")
        listed = self.run_cli("facts", "--drift")["facts"]
        self.assertEqual([e["key"] for e in listed], ["repo/x/visibility"])
        sources = {s["source"]: s for s in listed[0]["sources"]}
        self.assertEqual(
            {name: (s["value"], s["observed"]) for name, s in sources.items()},
            {"settings.toml": ("private", False), "github": ("public", True)},
        )
        self.assertTrue(all(s["set"] for s in sources.values()))
        self.assertEqual(len(self.run_cli("facts")["facts"]), 2)
        self.assertEqual([e["key"] for e in self.run_cli("facts", "repo/x/default")["facts"]],
                         ["repo/x/default"])
        # A source's value is replaced; the same value keeps its set time.
        self.run_cli("fact", "set", "repo/x/visibility", "public", "--source", "settings.toml")
        self.assertEqual(self.run_cli("facts", "--drift")["facts"], [])
        before = self.run_cli("facts", "repo/x/visibility")["facts"][0]["sources"]
        self.run_cli("fact", "set", "repo/x/visibility", "public", "--source", "settings.toml")
        self.assertEqual(self.run_cli("facts", "repo/x/visibility")["facts"][0]["sources"], before)
        self.run_cli("fact", "set", "repo/x/visibility", "private", "--source", "settings.toml")
        self.assertEqual(len(self.run_cli("facts", "--drift")["facts"]), 1)
        self.run_cli("fact", "unset", "repo/x/visibility", "--source", "settings.toml")
        self.assertEqual(self.run_cli("facts", "--drift")["facts"], [])
        self.run_cli("fact", "unset", "repo/x/visibility", "--source", "settings.toml", fail=True)
        self.run_cli("fact", "set", "", "v", "--source", "s", fail=True)

    def test_orient_lists_drift_and_changes_no_work_item(self):
        self.run_cli("new", "Item", "--next", "go")
        before = self.run_cli("list", "--all")
        self.assertEqual(self.run_cli("orient", "--offline")["drift"], [])
        self.run_cli("fact", "set", "repo/x/visibility", "private", "--source", "settings.toml")
        self.run_cli("fact", "set", "repo/x/visibility", "public", "--source", "github", "--observed")
        (entry,) = self.run_cli("orient", "--offline")["drift"]
        self.assertEqual(entry["key"], "repo/x/visibility")
        self.assertEqual({s["source"] for s in entry["sources"]}, {"settings.toml", "github"})
        self.assertEqual(self.run_cli("list", "--all"), before)

    def test_export_is_unchanged_by_tracking_and_facts(self):
        self.tracked()
        self.run_cli("sync")
        self.run_cli("fact", "set", "k", "v", "--source", "s")
        out = self.root / "export.json"
        self.run_cli("export", "--out", out)
        self.assertEqual(
            sorted(json.loads(out.read_text())),
            ["arrivals", "claims", "departures", "edges", "events", "exported", "links",
             "parents", "schema_version", "work_items"],
        )
