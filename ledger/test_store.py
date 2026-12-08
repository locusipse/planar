import json
from pathlib import Path
import subprocess
import tempfile
import unittest


CLI = Path(__file__).with_name("planar")


class LocalWorkflowTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.directory = self.root / "store"

    def cli(self, *args, fail=False):
        result = subprocess.run(
            [CLI, "--directory", self.directory, "--json", *args],
            capture_output=True,
            text=True,
            timeout=15,
        )
        if fail:
            self.assertNotEqual(result.returncode, 0)
            return result.stderr
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def test_round_trip_retry_and_rollback(self):
        ident = self.cli("new", "Milestone", "--next", "Review")
        self.cli("link", str(ident), "spec.md", "--kind", "doc")
        self.cli("event", "handoff", "--item", str(ident))
        self.cli("event", "standalone")
        self.cli("update", str(ident), "--status", "done")
        source = self.root / "export.json"
        self.cli("export", "--out", source)
        original = json.loads(source.read_text())
        self.directory = self.root / "destination"
        broken = json.loads(source.read_text())
        broken["events"].append(broken["events"][0])
        invalid = self.root / "invalid.json"
        invalid.write_text(json.dumps(broken))
        self.cli("import", invalid, fail=True)
        self.assertEqual([], self.cli("list", "--all")["work_items"])
        self.cli("import", source)
        self.cli("import", source)
        self.assertEqual(
            "standalone", self.cli("history", "--unattached")["events"][0]["summary"]
        )
        self.assertEqual([], self.cli("orient", "--offline")["work_items"])
        result = self.root / "roundtrip.json"
        self.cli("export", "--out", result)
        restored = json.loads(result.read_text())
        for table in ("work_items", "events", "links"):
            self.assertEqual(original[table], restored[table])
        self.cli("new", "Second", "--next", "Later")
        self.cli("import", source)
        self.assertEqual(2, len(self.cli("list", "--all")["work_items"]))

    def test_commit_attribution_and_item_update_are_atomic(self):
        repo = self.root / "repo"
        subprocess.run(["git", "init", "-q", "-b", "main", repo], check=True)
        subprocess.run(
            [CLI, "--directory", self.directory, "setup-hooks", "--repo", repo],
            check=True,
            capture_output=True,
        )
        subprocess.run(
            [
                "git",
                "-C",
                repo,
                "-c",
                "user.name=Test",
                "-c",
                "user.email=test@example.invalid",
                "-c",
                "commit.gpgSign=false",
                "commit",
                "-q",
                "--allow-empty",
                "-m",
                "work",
            ],
            check=True,
        )
        ident = str(self.cli("new", "Task", "--next", "Record"))
        self.cli("attribute", "9999", "--repo", repo, "--actor", "codex", fail=True)
        (event,) = self.cli("orient", "--offline")["unclaimed_commits"]
        sha = self.cli(
            "attribute", ident, "--repo", repo, "--actor", "codex", "--next", "Review"
        )
        self.assertEqual(event["commit_hash"], sha)
        history = self.cli("history", "--item", ident)
        self.assertEqual("Review", history["work_items"][0]["next_step"])
        self.assertEqual("codex", history["events"][0]["actor"])
        self.assertEqual([], self.cli("orient", "--offline")["unclaimed_commits"])
