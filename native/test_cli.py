"""Verify the executable at its public interface against the Python ledger."""
from pathlib import Path
import json
import sqlite3
import subprocess
import sys
import tempfile
import unittest

BINARY = Path(sys.argv.pop(1)).resolve()
REFERENCE = Path(__file__).resolve().parents[1] / "ledger" / "planar"


class NativeLedger(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.directory = self.root / "ledger's home"

    def cli(self, *args, program=BINARY, check=True, cwd=None):
        return subprocess.run([program, "--directory", self.directory, *args],
                              cwd=cwd, check=check, capture_output=True, text=True)

    def test_orientation_and_text_match(self):
        def ref(*args):
            return self.cli(*args, program=REFERENCE)
        ref("new", "Prepare café", "--next", "Review", "--repo", "/tmp/a")
        ref("new", "Next", "--next", "Build")
        ref("link", "1", "docs/spec.md", "--kind", "doc")
        ref("claim", "2", "--holder", "worker")
        ref("blocked-by", "1", "2")
        ref("part-of", "1", "--parent", "2")
        for program in (REFERENCE, BINARY):
            result = json.loads(self.cli("--json", "orient", "--offline", program=program).stdout)
            del result["at"]
            if program == REFERENCE:
                expected = result
            else:
                self.assertEqual(result, expected)
        args = ("orient", "--offline", "--events", "0")
        self.assertEqual(self.cli(*args).stdout, ref(*args).stdout)

    def test_commit_while_locked_and_replay(self):
        repo = self.root / "git repo"
        subprocess.run(["git", "init", "-q", repo], check=True)
        self.cli("orient", "--offline")
        self.cli("setup-hooks", "--repo", repo, "--dry-run")
        hook = repo / ".git/hooks/post-commit"
        self.assertFalse(hook.exists())
        self.cli("setup-hooks", "--repo", repo)
        self.cli("setup-hooks", "--repo", repo)
        with sqlite3.connect(self.directory / "ledger.db") as db:
            db.execute("BEGIN IMMEDIATE")
            subprocess.run(["git", "-C", repo, "-c", "user.name=Test", "-c",
                            "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
                            "commit", "--allow-empty", "-qm", "capture 'Ω'"], check=True, timeout=10)
            receipt, = (self.directory / "pending").glob("*.json")
            payload = receipt.read_bytes()
        with sqlite3.connect(self.directory / "ledger.db") as db:
            self.assertEqual(db.execute("SELECT COUNT(*) FROM events").fetchone()[0], 0)
        for _ in range(2):
            receipt.write_bytes(payload)
            result = json.loads(self.cli("--json", "orient", "--offline").stdout)
            self.assertFalse(receipt.exists())
            event, = result["unclaimed_commits"]
            self.assertEqual(event["summary"], "capture 'Ω'")
            self.assertEqual(event["repo"], str(repo.resolve()))
            self.assertEqual(result["events"], [event])
        hook.write_text("#!/bin/sh\nexit 8\n")
        self.assertNotEqual(self.cli("setup-hooks", "--repo", repo, check=False).returncode, 0)
        self.assertIn("exit 8", hook.read_text())

    def test_receipts_cross_implementations(self):
        repo = self.root / "repo"
        subprocess.run(["git", "init", "-q", repo], check=True)
        subprocess.run(["git", "-C", repo, "-c", "user.name=Test", "-c",
                        "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
                        "commit", "--allow-empty", "-qm", "mixed publishers"], check=True)
        for publisher, reader in ((REFERENCE, BINARY), (BINARY, REFERENCE)):
            self.cli("capture-head", program=publisher, cwd=repo)
            receipt, = (self.directory / "pending").glob("*.json")
            self.assertRegex(receipt.name, r"^[0-9]{20}-")
            result = json.loads(self.cli("--json", "orient", "--offline", program=reader).stdout)
            self.assertEqual([e["summary"] for e in result["events"]], ["mixed publishers"])
            self.assertFalse(receipt.exists())

    def test_query_parity_including_transferred_and_unattached(self):
        def ref(*args):
            return self.cli(*args, program=REFERENCE)
        ref("new", "Straße", "--next", "Read")
        ref("new", "Closed", "--next", "Stop", "--status", "done")
        ref("new", "Move", "--next", "Send")
        ref("link", "1", "docs/100%_literal", "--kind", "doc")
        ref("event", "ΟΣ", "--item", "1")
        ref("event", "unattached record")
        ref("transfer", "3", "--to", "22222222-2222-4222-8222-222222222222",
            "--out", self.root / "transfer.json")
        for args in (("list",), ("list", "--all"), ("history",),
                     ("history", "--item", "3"), ("history", "--unattached"),
                     *(("history", "--search", term) for term in
                       ("STRASSE", "ος", "100%_", "1", "work_item_id", "22", "missing"))):
            for prefix in ((), ("--json",)):
                with self.subTest(args=args, prefix=prefix):
                    got = self.cli(*prefix, *args).stdout
                    want = ref(*prefix, *args).stdout
                    if prefix:
                        self.assertEqual(json.loads(got), json.loads(want))
                    else:
                        self.assertEqual(got, want)
        for args in (("history", "--item", "88"), ("history", "--item", "1", "--unattached")):
            self.assertNotEqual(self.cli(*args, check=False).returncode, 0)

    def test_export_and_reference_restore(self):
        def ref(*args):
            return self.cli(*args, program=REFERENCE)
        ref("new", "work", "--next", "review", "--repo", "a")
        ref("claim", "1", "--holder", "worker")
        ref("event", "an observation")
        reference = self.root / "reference.json"
        ref("export", "--out", reference)
        dest = self.root / "copy.json"
        dest.write_text("previous")
        self.assertEqual(json.loads(self.cli("--json", "export", "--out", dest).stdout), str(dest))
        got, want = (json.loads(p.read_bytes()) for p in (dest, reference))
        got.pop("exported")
        want.pop("exported")
        self.assertEqual(got, want)
        for suffix in ("", "-wal", "-shm", "-journal"):
            path = self.directory / ("ledger.db" + suffix)
            self.assertNotEqual(self.cli("export", "--out", path, check=False).returncode, 0)
        alias = self.root / "alias"
        alias.symlink_to(self.directory / "ledger.db")
        self.assertNotEqual(self.cli("export", "--out", alias, check=False).returncode, 0)
        self.assertTrue(alias.is_symlink())
        self.directory = self.root / "restored"
        ref("restore", dest, "--previous-home-offline")
        self.assertEqual(json.loads(ref("--json", "history").stdout)["work_items"][0]["claim"]["holder"], "worker")

    def test_foreign_and_future_databases_untouched(self):
        self.directory.mkdir()
        path = self.directory / "ledger.db"
        for stmt in ("CREATE TABLE foreign_data(x)", "PRAGMA user_version=99"):
            with sqlite3.connect(path) as db:
                db.execute(stmt)
            before = path.read_bytes()
            self.assertNotEqual(self.cli("orient", "--offline", check=False).returncode, 0)
            self.assertEqual(path.read_bytes(), before)

    def test_malformed_receipt_survives(self):
        self.cli("orient", "--offline")
        path = self.directory / "pending/bad.json"
        path.write_text("{}")
        self.assertNotEqual(self.cli("orient", "--offline", check=False).returncode, 0)
        self.assertTrue(path.exists())


if __name__ == "__main__":
    unittest.main()
