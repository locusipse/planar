import json
from pathlib import Path
import subprocess
import tempfile
import unittest


CLI = Path(__file__).with_name("planar")


class HandoffTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    def cli(self, home, *args, fails=False):
        result = subprocess.run(
            [CLI, "--directory", self.root / home, "--json", *args],
            capture_output=True,
            text=True,
            timeout=10,
        )
        if fails:
            self.assertNotEqual(0, result.returncode, result.stdout)
            return result.stderr
        self.assertEqual(0, result.returncode, result.stderr)
        return json.loads(result.stdout)

    def test_single_authority_through_interruption_replay_and_return(self):
        first = self.cli("first", "home")
        second = self.cli("second", "home")
        self.cli("first", "new", "private unrelated work", "--next", "stay here")
        self.cli("first", "new", "moving", "--next", "continue")
        self.cli("first", "blocked-by", "2", "1")
        self.cli("first", "event", "context", "--item", "2")
        self.cli("first", "link", "2", "spec.md", "--kind", "doc")
        self.cli("first", "part-of", "2", "--parent", "1")
        self.cli("first", "part-of", "1", "--parent", "2", fails=True)
        lease = self.cli("first", "claim", "2", "--holder", "agent")
        self.assertEqual(1, lease["generation"])
        packet = self.root / "handoff.json"

        def send(out, fails=False):
            return self.cli(
                "first",
                "transfer",
                "2",
                "--to",
                second,
                "--generation",
                "1",
                "--holder",
                "agent",
                "--out",
                out,
                fails=fails,
            )

        send(self.root / "missing" / "handoff.json", fails=True)
        self.cli(
            "first", "renew", "2", "--holder", "agent", "--generation", "1", fails=True
        )
        self.cli("first", "claim", "2", "--holder", "other", fails=True)
        self.cli("first", "update", "2", "--next", "oops", fails=True)
        send(packet)
        self.assertNotIn("private unrelated work", packet.read_text())
        self.cli("wrong", "accept", packet, fails=True)
        ident = str(self.cli("second", "accept", packet))
        self.assertEqual(ident, str(self.cli("second", "accept", packet)))
        self.assertEqual(
            "context",
            next(
                e["summary"]
                for e in self.cli("second", "history", "--item", ident)["events"]
                if e["summary"] == "context"
            ),
        )
        self.assertEqual(
            [{"home": first, "target": 1}], self.cli("second", "dependencies", ident)
        )
        received = self.cli("second", "history", "--item", ident)["work_items"][0]
        self.assertEqual({"home": first, "target": 1}, received["part_of"])
        back = self.root / "back.json"
        self.cli("second", "transfer", ident, "--to", first, "--out", back)
        returned = str(self.cli("first", "accept", back))
        self.assertNotEqual("2", returned)
        self.assertEqual(ident, str(self.cli("second", "accept", packet)))
        self.cli("second", "claim", ident, "--holder", "other", fails=True)
        self.assertGreater(
            self.cli("first", "claim", returned, "--holder", "returned")["generation"],
            1,
        )
        backup = self.root / "backup.json"
        self.cli("second", "export", "--out", backup)
        self.cli("restored", "import", backup, fails=True)
        self.cli("restored", "restore", backup, "--previous-home-offline")
        self.assertEqual(second, self.cli("restored", "home"))
        self.cli("restored", "claim", ident, "--holder", "stale", fails=True)
