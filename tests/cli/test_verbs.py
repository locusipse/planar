"""One scenario for each kind of command: claims, dependencies, records,
attribution, transfer, export and import, hooks and upgrades. Each works on
ledgers and repositories in a temporary folder."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile
import time
import unittest

from support import BINARY

HOOKED = ["git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
          "-c", "commit.gpgsign=false"]


class Case(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.directory = self.root / "ledger"

    def cli(self, *args):
        return subprocess.run([BINARY, "--directory", self.directory, *map(str, args)],
                              capture_output=True, text=True, timeout=30)

    def run_json(self, *args):
        result = self.cli("--json", *args)
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def refused(self, name, *args):
        result = self.cli(*args)
        self.assertEqual((result.returncode, result.stderr), (1, f"error: planar: {name}\n"), args)

    def repository(self, name="repo"):
        repo = self.root / name
        subprocess.run(["git", "init", "-q", "-b", "main", repo], check=True)
        return repo

    def commit(self, repo, subject="work"):
        subprocess.run([*HOOKED, "-C", repo, "commit", "-q", "--allow-empty", "-m", subject],
                       check=True, timeout=30)
        return subprocess.check_output(["git", "-C", repo, "rev-parse", "HEAD"], text=True).strip()


class ClaimTest(Case):
    def test_renew_extends_and_refusals_name_the_reason(self):
        self.run_json("new", "Item", "--next", "n")
        claimed = self.run_json("claim", "1", "--holder", "claude", "--seconds", "60")
        self.assertEqual(claimed["generation"], 1)
        renewed = self.run_json("renew", "1", "--holder", "claude", "--generation", "1", "--seconds", "3600")
        self.assertEqual(renewed["generation"], 1)
        self.assertGreater(renewed["expires"], claimed["expires"])
        self.refused("InvalidLeaseDuration", "renew", "1", "--holder", "claude", "--generation", "1",
                     "--seconds", "0")
        self.refused("EmptyHolder", "release", "1", "--holder", " ", "--generation", "1")
        self.run_json("complete", "1", "--holder", "claude", "--generation", "1")
        self.assertEqual(self.run_json("list", "--all")["work_items"][0]["status"], "done")
        self.refused("AlreadyHeldOrCompleted", "claim", "1", "--holder", "other")

    def test_a_claim_or_renewal_without_seconds_lasts_fifteen_minutes(self):
        self.run_json("new", "Item", "--next", "n")
        for args in (("claim", "1", "--holder", "claude"),
                     ("renew", "1", "--holder", "claude", "--generation", "1")):
            before = int(time.time())
            expires = self.run_json(*args)["expires"]
            after = int(time.time())
            end = datetime.strptime(expires, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)
            self.assertTrue(before + 900 <= end.timestamp() <= after + 900, (args[0], expires))

    def test_a_claim_lasts_at_most_a_year(self):
        self.run_json("new", "Item", "--next", "n")
        claim = ("claim", "1", "--holder", "claude", "--seconds")
        self.refused("InvalidLeaseDuration", *claim, "31536001")
        self.assertEqual(self.run_json(*claim, "31536000")["generation"], 1)

    def test_racing_claims_and_fencing_across_expiry(self):
        self.run_json("new", "A", "--next", "start")
        with ThreadPoolExecutor(2) as pool:
            results = list(pool.map(lambda name: self.cli("claim", "1", "--holder", name, "--seconds", "2"),
                                    ("first", "second")))
        self.assertEqual(sorted(r.returncode for r in results), [0, 1])
        winner = "first" if results[0].returncode == 0 else "second"
        time.sleep(3.1)
        self.assertEqual(self.run_json("claim", "1", "--holder", "next")["generation"], 2)
        for verb in ("renew", "complete", "release"):
            self.assertEqual(self.cli(verb, "1", "--holder", winner, "--generation", "1").returncode, 1, verb)
        self.assertEqual(self.cli("update", "1", "--next", "unheld").returncode, 1)
        self.run_json("complete", "1", "--holder", "next", "--generation", "2", "--note", "handoff")
        item, = self.run_json("list", "--all")["work_items"]
        self.assertEqual((item["status"], item["next_step"]), ("done", "handoff"))


class DependencyTest(Case):
    def test_parent_and_dependency_show_in_dependencies(self):
        self.run_json("new", "Parent", "--next", "n")
        self.run_json("new", "Child", "--next", "n")
        self.run_json("part-of", "2", "--parent", "1")
        self.run_json("blocked-by", "2", "1")
        self.assertEqual(self.run_json("dependencies", "2"), [{"home": "", "target": 1}])


class RecordTest(Case):
    def test_record_commit_records_an_unclaimed_event_once(self):
        for _ in range(2):
            self.run_json("record-commit", "--repo", self.root / "a", "--commit", "571745d",
                          "--subject", "Subject\nbody", "--branch", "main")
        event, = self.run_json("history", "--unattached")["events"]
        self.assertEqual((event["summary"], event["actor"]), ("Subject", "unclaimed"))

    def test_a_commit_recorded_without_a_subject_has_none(self):
        self.run_json("record-commit", "--repo", "/gone", "--commit", "571745d", "--branch", "main")
        event, = self.run_json("history", "--unattached")["events"]
        self.assertEqual(event["summary"], "")

    def test_a_short_prefix_names_no_commit(self):
        sha = "571745d" + "0" * 33
        self.run_json("record-commit", "--repo", "/gone", "--commit", sha, "--branch", "main")
        self.run_json("new", "Task", "--next", "n")
        self.refused("UnknownCommit", "attach", "1", sha[:6], "--repo", "/gone")
        self.assertEqual(self.run_json("attach", "1", sha[:7], "--repo", "/gone"), sha)

    def test_search_matches_values_not_field_names(self):
        self.run_json("event", 'He said "ready"')
        self.assertEqual(len(self.run_json("history", "--search", 'said "ready"')["events"]), 1)
        self.assertEqual(self.run_json("history", "--search", "work_item_id")["events"], [])

    def test_list_and_history_as_text(self):
        self.run_json("new", "Ledger", "--next", "write", "--repo", "planar")
        listed = self.cli("list").stdout
        self.assertTrue(listed.startswith("#1 [active] Ledger\n  Updated "), listed)
        self.assertTrue(listed.endswith("Next: write\n  Repository: planar\n"), listed)
        self.run_json("event", "Reviewed", "--item", "1", "--actor", "claude")
        history = self.cli("history", "--item", "1").stdout
        self.assertIn("Events\n", history)
        self.assertIn(" claude #1 Reviewed", history)

    def test_attribution_and_the_item_update_happen_together(self):
        repo = self.repository()
        self.assertEqual(self.cli("setup-hooks", "--repo", repo).returncode, 0)
        sha = self.commit(repo)
        ident = str(self.run_json("new", "Task", "--next", "Record"))
        self.assertEqual(self.cli("attribute", "9999", "--repo", repo, "--actor", "codex").returncode, 1)
        event, = self.run_json("orient", "--offline")["unclaimed_commits"]
        self.assertEqual(event["commit_hash"], sha)
        self.assertEqual(self.run_json("attribute", ident, "--repo", repo, "--actor", "codex",
                                       "--next", "Review"), sha)
        history = self.run_json("history", "--item", ident)
        self.assertEqual(history["work_items"][0]["next_step"], "Review")
        self.assertEqual(history["events"][0]["actor"], "codex")
        self.assertEqual(self.run_json("orient", "--offline")["unclaimed_commits"], [])


class FactTest(Case):
    def test_drift_follows_the_sources(self):
        key = "repo/x/visibility"
        self.run_json("fact", "set", key, "private", "--source", "settings.toml")
        self.assertEqual(self.run_json("facts", "--drift")["facts"], [])
        self.run_json("fact", "set", key, "public", "--source", "github", "--observed")
        entry, = self.run_json("facts", "--drift")["facts"]
        self.assertEqual([(s["source"], s["observed"]) for s in entry["sources"]],
                         [("github", True), ("settings.toml", False)])
        self.assertEqual(len(self.run_json("orient", "--offline")["drift"]), 1)
        self.assertTrue(self.cli("facts", key).stdout.startswith(
            f"{key} (drift)\n  github (observed): public (set "))
        self.run_json("fact", "set", key, "public", "--source", "settings.toml")
        self.assertEqual(self.run_json("facts", "--drift")["facts"], [])
        self.run_json("fact", "unset", key, "--source", "github")
        self.assertEqual(len(self.run_json("facts")["facts"][0]["sources"]), 1)
        self.refused("NoSuchFact", "fact", "unset", key, "--source", "github")
        self.refused("EmptyFactName", "fact", "set", " ", "v", "--source", "s")


    def test_a_fact_keeps_its_set_time_while_its_value_stays(self):
        def set_at(value):
            self.run_json("fact", "set", "k", value, "--source", "s")
            fact, = self.run_json("facts")["facts"]
            source, = fact["sources"]
            return source["set"]
        first = set_at("a")
        time.sleep(1.1)  # times are whole seconds
        self.assertEqual(set_at("a"), first)
        self.assertNotEqual(set_at("b"), first)


class HookTest(Case):
    def test_setup_needs_a_database_named_ledger_db(self):
        result = subprocess.run([BINARY, "--database", self.root / "other.db", "setup-hooks", "--repo",
                                 self.repository()], capture_output=True, text=True)
        self.assertEqual((result.returncode, result.stderr),
                         (1, "error: planar: NonstandardHookDatabase\n"))

    def test_setup_leaves_existing_hooks(self):
        repo = self.repository()
        hook = repo / ".git/hooks/post-checkout"
        hook.write_text("#!/bin/sh\nexit 0\n")
        hook.chmod(0o755)
        result = self.cli("setup-hooks", "--repo", repo)
        self.assertEqual(result.returncode, 1)
        self.assertIn("active hooks", result.stderr)
        self.assertFalse((repo / ".git/hooks/post-commit").exists())
        self.assertFalse((self.directory / "ledger.db").exists())

    def test_setup_leaves_a_repository_that_is_set_up_otherwise(self):
        for key, value, reason in (
                ("core.hooksPath", "elsewhere", "already has a hooks path"),
                ("planar.ledgerDirectory", "/another/ledger", "already records to a different ledger")):
            repo = self.repository(key)
            subprocess.run(["git", "-C", repo, "config", key, value], check=True)
            result = self.cli("setup-hooks", "--repo", repo)
            self.assertEqual(result.returncode, 1, key)
            self.assertIn(reason, result.stderr)
            self.assertFalse((repo / ".git/hooks/post-commit").exists())

    def test_the_hook_leaves_a_receipt_that_is_recorded_once(self):
        repo = self.repository()
        self.assertEqual(self.cli("setup-hooks", "--repo", repo, "--dry-run").returncode, 0)
        self.assertFalse(self.directory.exists())
        self.assertEqual(self.cli("setup-hooks", "--repo", repo).returncode, 0)
        sha = self.commit(repo, "one observation")
        queue = self.directory / "pending"
        receipt, = queue.glob("*.json")
        (queue / "duplicate.json").write_bytes(receipt.read_bytes())
        with ThreadPoolExecutor(2) as pool:
            list(pool.map(lambda _: self.cli("list"), range(2)))
        event, = self.run_json("history", "--unattached")["events"]
        self.assertEqual((event["commit_hash"], event["summary"]), (sha, "one observation"))
        self.assertEqual(list(queue.glob("*.json")), [])

    def test_receipts_of_one_second_keep_their_order(self):
        self.run_json("list")
        queue = self.directory / "pending"
        queue.mkdir(exist_ok=True)
        for number, sha in enumerate(("f" * 40, "a" * 40)):
            (queue / f"{number}.json").write_text(json.dumps(
                dict(repo=str(self.root), branch="main", commit_hash=sha,
                     time="2026-12-08T00:00:00Z", summary=str(number))))
        events = self.run_json("history", "--unattached")["events"]
        self.assertEqual([e["summary"] for e in sorted(events, key=lambda e: e["id"])], ["0", "1"])


class TransferTest(Case):
    def cli_at(self, home, *args):
        self.directory = self.root / home
        return self.cli(*args)

    def json_at(self, home, *args):
        self.directory = self.root / home
        return self.run_json(*args)

    def test_one_ledger_holds_an_item_through_failure_replay_and_return(self):
        first = self.json_at("first", "home")
        second = self.json_at("second", "home")
        self.json_at("first", "new", "private unrelated work", "--next", "stay here")
        self.json_at("first", "new", "moving", "--next", "continue")
        self.json_at("first", "blocked-by", "2", "1")
        self.json_at("first", "event", "context", "--item", "2")
        self.json_at("first", "link", "2", "spec.md", "--kind", "doc")
        self.json_at("first", "part-of", "2", "--parent", "1")
        self.assertEqual(self.cli_at("first", "part-of", "1", "--parent", "2").returncode, 1)
        self.assertEqual(self.json_at("first", "claim", "2", "--holder", "agent")["generation"], 1)
        packet = self.root / "handoff.json"
        send = ("transfer", "2", "--to", second, "--generation", "1", "--holder", "agent", "--out")
        self.assertEqual(self.cli_at("first", *send, self.root / "missing" / "handoff.json").returncode, 1)
        # The failed write still left the item handed off.
        for args in (("renew", "2", "--holder", "agent", "--generation", "1"),
                     ("claim", "2", "--holder", "other"), ("update", "2", "--next", "oops")):
            self.assertEqual(self.cli_at("first", *args).returncode, 1, args)
        self.assertEqual(self.cli_at("first", *send, packet).returncode, 0)
        self.assertNotIn("private unrelated work", packet.read_text())
        self.assertEqual(self.cli_at("wrong", "accept", packet).returncode, 1)
        ident = str(self.json_at("second", "accept", packet))
        self.assertEqual(str(self.json_at("second", "accept", packet)), ident)
        history = self.json_at("second", "history", "--item", ident)
        self.assertIn("context", [e["summary"] for e in history["events"]])
        self.assertEqual(history["work_items"][0]["part_of"], {"home": first, "target": 1})
        self.assertEqual(self.json_at("second", "dependencies", ident), [{"home": first, "target": 1}])
        back = self.root / "back.json"
        self.json_at("second", "transfer", ident, "--to", first, "--out", back)
        returned = str(self.json_at("first", "accept", back))
        self.assertNotEqual(returned, "2")
        # A reference to the receiving home is a local one there.
        self.assertEqual(self.json_at("first", "dependencies", returned), [{"home": "", "target": 1}])
        item, = self.json_at("first", "history", "--item", returned)["work_items"]
        self.assertEqual(item["part_of"], {"home": "", "target": 1})
        self.assertEqual(str(self.json_at("second", "accept", packet)), ident)
        self.assertEqual(self.cli_at("second", "claim", ident, "--holder", "other").returncode, 1)
        self.assertGreater(self.json_at("first", "claim", returned, "--holder", "returned")["generation"], 1)
        backup = self.root / "backup.json"
        self.json_at("second", "export", "--out", backup)
        self.assertEqual(self.cli_at("restored", "import", backup).returncode, 1)
        self.assertEqual(self.cli_at("restored", "restore", backup, "--previous-home-offline").returncode, 0)
        self.assertEqual(self.json_at("restored", "home"), second)
        self.assertEqual(self.cli_at("restored", "claim", ident, "--holder", "stale").returncode, 1)

    def test_a_transferred_item_goes_to_one_home_and_loses_its_claim(self):
        home, other = self.json_at("b", "home"), self.json_at("c", "home")
        self.json_at("a", "new", "Moving", "--next", "n")
        self.json_at("a", "claim", "1", "--holder", "agent")
        send = ("transfer", "1", "--holder", "agent", "--generation", "1", "--out", self.root / "packet.json")
        self.assertEqual(self.cli_at("a", *send, "--to", home).returncode, 0)
        item, = self.json_at("a", "history", "--item", "1")["work_items"]
        self.assertNotIn("claim", item)
        self.refused("AuthorityTransferred", *send, "--to", other)

    def test_an_item_is_not_transferred_to_its_own_home(self):
        self.run_json("new", "item", "--next", "n")
        self.refused("SameLedger", "transfer", "1", "--to", self.run_json("home"),
                     "--out", self.root / "packet.json")

    def test_a_packet_may_not_be_written_into_the_ledger(self):
        home = self.json_at("b", "home")
        self.json_at("a", "new", "Moving", "--next", "n")
        self.refused("PacketInsideLedger", "transfer", "1", "--to", home, "--out", self.root / "a/packet.json")


class SnapshotTest(Case):
    def test_export_import_round_trip_retry_and_rollback(self):
        ident = str(self.run_json("new", "Milestone", "--next", "Review"))
        self.run_json("link", ident, "spec.md", "--kind", "doc")
        self.run_json("event", "handoff", "--item", ident)
        self.run_json("event", "standalone")
        self.run_json("update", ident, "--status", "done")
        source = self.root / "export.json"
        self.assertEqual(self.run_json("export", "--out", source), str(source))
        original = json.loads(source.read_text())
        self.directory = self.root / "destination"
        broken = json.loads(source.read_text())
        broken["events"].append(broken["events"][0])
        invalid = self.root / "invalid.json"
        invalid.write_text(json.dumps(broken))
        self.assertEqual(self.cli("import", invalid).returncode, 1)
        self.assertEqual(self.run_json("list", "--all")["work_items"], [])
        self.assertIsNone(self.run_json("import", source))
        self.assertIsNone(self.run_json("import", source))
        self.assertEqual(self.run_json("history", "--unattached")["events"][0]["summary"], "standalone")
        self.assertEqual(self.run_json("orient", "--offline")["work_items"], [])
        again = self.root / "roundtrip.json"
        self.run_json("export", "--out", again)
        restored = json.loads(again.read_text())
        for table in ("work_items", "events", "links"):
            self.assertEqual(restored[table], original[table])
        self.run_json("new", "Second", "--next", "Later")
        self.assertIsNone(self.run_json("import", source))
        self.assertEqual(len(self.run_json("list", "--all")["work_items"]), 2)

    def test_an_export_goes_only_into_an_empty_ledger(self):
        def export(home):
            self.directory = self.root / home
            path = self.root / f"{home}.json"
            self.run_json("export", "--out", path)
            return path
        empty = export("empty")
        self.directory = self.root / "full"
        self.run_json("new", "Work", "--next", "n")
        full = export("full")
        self.directory = self.root / "used"
        self.run_json("new", "Other", "--next", "n")
        self.refused("ImportRequiresEmptyLedger", "import", full)
        # A ledger restored from an empty export takes no other one.
        self.directory = self.root / "restored"
        self.assertEqual(self.cli("restore", empty, "--previous-home-offline").returncode, 0)
        self.refused("ImportRequiresEmptyLedger", "restore", full, "--previous-home-offline")

    def test_an_unreadable_time_is_never_committed(self):
        self.run_json("new", "record", "--next", "step")
        path = self.root / "snapshot.json"
        self.run_json("export", "--out", path)
        snapshot = json.loads(path.read_text())
        snapshot["work_items"][0]["updated"] = "unknown time"
        path.write_text(json.dumps(snapshot))
        self.directory = self.root / "target"
        self.assertEqual(self.cli("import", path).returncode, 1)
        self.assertEqual(self.run_json("list", "--all")["work_items"], [])

    def test_an_export_without_later_tables_is_oriented(self):
        then = "2026-01-01T00:00:00Z"
        rows = [dict(id=i, title="Work", updated=then, created=then, status=status,
                     next_step="Review", repos="[]", prs="[]")
                for i, status in enumerate(("active", "done"), 1)]
        event = dict(id=1, actor="unclaimed", commit_hash="abc", work_item_id=None,
                     time=time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), summary="change",
                     repo="src", branch="main")
        link = dict(id=1, kind="doc", target="spec.md", added=then, work_item_id=2)
        path = self.root / "snapshot.json"
        path.write_text(json.dumps(dict(schema_version=1, work_items=rows, links=[link], events=[event])))
        self.assertIsNone(self.run_json("import", path))
        view = self.run_json("orient", "--offline", "--events", "0")
        self.assertEqual([item["id"] for item in view["work_items"]], [1])
        self.assertEqual(view["problems"][0]["kind"], "stale")
        self.assertEqual(view["unclaimed_commits"], [event])
        self.assertEqual(view["events"], [])
        done = self.run_json("history", "--item", "2")["work_items"][0]
        self.assertEqual(done["links"][0]["target"], "spec.md")


class UpgradeTest(Case):
    def test_a_migration_that_fails_changes_nothing(self):
        self.run_json("new", "kept", "--next", "n")
        path = self.directory / "ledger.db"
        # The fourth migration can apply again. The fifth cannot: an index has
        # the name of its table. Nothing of the fourth may stay.
        with closing(sqlite3.connect(path)) as db:
            db.execute("DROP TABLE repository_heads")
            db.execute("DROP TABLE repositories")
            db.execute("DROP TABLE facts")
            db.execute("CREATE INDEX facts ON work_items(title)")
            db.execute("DELETE FROM _sqlx_migrations WHERE version >= 4")
            db.commit()
        before = path.read_bytes()
        result = self.cli("list")
        self.assertEqual(result.returncode, 1)
        self.assertIn("already an index named facts", result.stderr)
        self.assertEqual(path.read_bytes(), before)

    def test_another_database_is_refused_without_adding_tables(self):
        self.directory.mkdir()
        path = self.directory / "ledger.db"
        with closing(sqlite3.connect(path)) as db:
            db.execute("CREATE TABLE inventory(sku TEXT PRIMARY KEY)")
            db.execute("INSERT INTO inventory VALUES ('original')")
            db.commit()
        self.assertEqual(self.cli("list").returncode, 1)
        with closing(sqlite3.connect(path)) as db:
            self.assertEqual(db.execute("SELECT name FROM sqlite_schema WHERE type='table'").fetchall(),
                             [("inventory",)])
            self.assertEqual(db.execute("SELECT * FROM inventory").fetchall(), [("original",)])


if __name__ == "__main__":
    unittest.main()
