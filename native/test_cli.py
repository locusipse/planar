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
