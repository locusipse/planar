import concurrent.futures
import contextlib
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

import capture


class GitCaptureTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.root = Path(scratch.name).resolve()
        self.repo = self.root / "checkout"
        self.store = self.root / "ledger directory"
        subprocess.run(["git", "init", "-q", "-b", "main", self.repo], check=True)
        for key, value in (("user.name", "Test"), ("user.email", "test@example.invalid"),
                           ("commit.gpgSign", "false")):
            capture.git(self.repo, "config", key, value)

    def setup_hooks(self, preview=False):
        with contextlib.redirect_stdout(io.StringIO()):
            capture.setup(self.repo, self.store, preview)

    def test_commit_returns_with_receipt_and_concurrent_ingestion_is_idempotent(self):
        self.setup_hooks(preview=True)
        self.assertFalse(self.store.exists())
        self.setup_hooks()
        capture.git(self.repo, "commit", "-q", "--allow-empty", "-m", "one observation")
        expected = capture.git(self.repo, "rev-parse", "HEAD")
        queue = self.store / "pending"
        receipt, = queue.glob("*.json")
        (queue / "duplicate.json").write_bytes(receipt.read_bytes())
        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            list(pool.map(capture.drain, [self.store, self.store]))
        row, = capture.drain(self.store)
        self.assertEqual(expected, row["commit_hash"])
        self.assertEqual("one observation", row["summary"])
        self.assertEqual([], list(queue.glob("*.json")))

    def test_receipts_in_one_second_keep_observation_order(self):
        self.store.mkdir()
        queue = self.store / "pending"
        queue.mkdir()
        for n, sha in enumerate(("f"*40,"a"*40)):
            row = dict(repo=str(self.repo), branch="main", commit_hash=sha,
                       time="2026-12-08T00:00:00Z", summary=str(n))
            (queue/f"{n}.json").write_text(json.dumps(row), encoding="utf-8")
        self.assertEqual(["0","1"], [r["summary"] for r in capture.drain(self.store)])

    def test_existing_hooks_survive_setup(self):
        hook = self.repo / ".git/hooks/post-checkout"
        hook.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        os.chmod(hook, 0o755)
        with self.assertRaisesRegex(ValueError, "active hooks"):
            self.setup_hooks()
        self.assertFalse(self.store.exists())
