"""Ledgers, exports, packets and hooks that a released executable wrote.

`released/` was made with planar 0.1.0-native.11 from invented data, in
/private/tmp/planar-fixture, which does not have to exist. `expected.json` is
what that release printed for a copy of the ledger. The one edit made by hand:
the end of the held claim was moved to the year 9999, so that it stays held."""
from contextlib import closing
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
import unittest

from support import BINARY

RELEASED = Path(__file__).resolve().parent / "released"
EXPECTED = json.loads((RELEASED / "expected.json").read_text(encoding="utf-8"))
SCHEMA = "SELECT type, name, sql FROM sqlite_schema ORDER BY name"
HISTORY = "SELECT version, description, success, checksum FROM _sqlx_migrations ORDER BY version"


def commit(repo, subject):
    subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                    "-c", "commit.gpgsign=false", "-C", repo, "commit", "-q", "--allow-empty",
                    "-m", subject], check=True, timeout=30)


class Case(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()

    def cli(self, directory, *args, program=BINARY, check=True, cwd=None):
        return subprocess.run([program, "--directory", directory, *map(str, args)], cwd=cwd or self.root,
                              capture_output=True, text=True, check=check, timeout=30)

    def run_json(self, directory, *args):
        return json.loads(self.cli(directory, "--json", *args).stdout)

    def copy(self, database="ledger.db", receipts=False):
        directory = self.root / Path(database).stem
        directory.mkdir()
        shutil.copy(RELEASED / database, directory / "ledger.db")
        if receipts:
            shutil.copytree(RELEASED / "pending", directory / "pending")
        return directory

    def exported(self, directory):
        out = self.root / "out.json"
        self.cli(directory, "export", "--out", out)
        document = json.loads(out.read_text(encoding="utf-8"))
        del document["exported"]
        return document


class ReleasedLedgerTest(Case):
    def released_export(self):
        document = json.loads((RELEASED / "export.json").read_text(encoding="utf-8"))
        del document["exported"]
        return document

    def rows(self, directory, query):
        with closing(sqlite3.connect(directory / "ledger.db")) as db:
            return db.execute(query).fetchall()

    def test_it_reads_as_the_release_read_it(self):
        directory = self.copy(receipts=True)
        before = self.rows(directory, SCHEMA), self.rows(directory, HISTORY)
        for name, args in (("list", ("list", "--all")), ("history", ("history",)), ("facts", ("facts",)),
                           ("drift", ("facts", "--drift")), ("repositories", ("repo", "list")),
                           ("dependencies", ("dependencies", "2"))):
            with self.subTest(name=name):
                self.assertEqual(self.run_json(directory, *args), EXPECTED[name])
                self.assertEqual(self.cli(directory, *args).stdout, EXPECTED[name + "_text"])
        # The queued receipt was recorded, and the only change to the ledger is
        # the migration that adds the registry's tables.
        self.assertEqual(list((directory / "pending").glob("*")), [])
        self.assertIn("waiting in the queue",
                      [e["summary"] for e in self.run_json(directory, "history")["events"]])
        schema, history = before
        self.assertEqual([row for row in self.rows(directory, SCHEMA) if row in schema], schema)
        applied = self.rows(directory, HISTORY)
        self.assertEqual(applied[:len(history)], history)
        self.assertEqual([row[:2] for row in applied[len(history):]], [(6, "registry")])
        self.assertEqual(self.run_json(directory, "home"), EXPECTED["home"])

    def test_it_exports_the_same_document_and_restores_it(self):
        directory = self.copy()
        self.assertEqual(self.exported(directory), self.released_export())
        restored = self.root / "restored"
        self.cli(restored, "restore", RELEASED / "export.json", "--previous-home-offline")
        self.assertEqual(self.exported(restored), self.released_export())
        # The release's digest of the same document is recognised.
        self.cli(restored, "restore", RELEASED / "export.json", "--previous-home-offline")

    def test_its_packets_are_accepted_once(self):
        directory = self.copy()
        count = len(self.run_json(directory, "list", "--all")["work_items"])
        self.assertEqual(self.run_json(directory, "accept", RELEASED / "back.json"), EXPECTED["returned"])
        self.assertEqual(len(self.run_json(directory, "list", "--all")["work_items"]), count)
        peer = self.copy("peer.db")
        self.assertEqual(self.run_json(peer, "home"), EXPECTED["peer"])
        first = self.run_json(peer, "accept", RELEASED / "packet.json")
        self.assertEqual(self.run_json(peer, "accept", RELEASED / "packet.json"), first)
        item, = self.run_json(peer, "history", "--item", str(first))["work_items"]
        self.assertEqual(item["title"], "Sell the cider")

    def test_its_claim_and_transfer_still_hold(self):
        directory = self.copy()
        for args in (("update", "1", "--title", "x"), ("claim", "4", "--holder", "di")):
            self.assertEqual(self.cli(directory, *args, check=False).returncode, 1, args)
        self.cli(directory, "update", "1", "--next", "Oil", "--holder", "ada", "--generation", "1")
        self.assertEqual(self.run_json(directory, "new", "Another", "--next", "n"), 7)


class ReleasedHookTest(Case):
    """A hook names the executable's path, so one that `setup-hooks` installed
    keeps working when the file at that path is replaced."""

    def setUp(self):
        super().setUp()
        self.program = self.root / "bin dir" / "planar"
        self.program.parent.mkdir()
        self.directory = self.root / "ledger's home"
        self.repo = self.root / "hooked"
        subprocess.run(["git", "init", "-q", "-b", "main", self.repo], check=True)

    def records_a_commit(self):
        commit(self.repo, "after the replacement")
        self.assertEqual(len(list((self.directory / "pending").glob("*.json"))), 1)
        events = self.run_json(self.directory, "history", "--unattached")["events"]
        self.assertEqual([e["summary"] for e in events], ["after the replacement"])
        # Setting up again accepts the hook that is there.
        hook = (self.repo / ".git/hooks/post-commit").read_bytes()
        self.cli(self.directory, "setup-hooks", "--repo", self.repo, program=self.program)
        self.assertEqual((self.repo / ".git/hooks/post-commit").read_bytes(), hook)

    def test_the_hook_as_the_release_wrote_it(self):
        shutil.copy(BINARY, self.program)
        hook = self.repo / ".git/hooks/post-commit"
        text = (RELEASED / "post-commit").read_text()
        home = str(self.directory).removeprefix(str(self.root) + "/").replace("'", "'\\''")
        hook.write_text(text.replace("@PROGRAM@", str(self.program)).replace("@ROOT@", str(self.root))
                        .replace("@HOME@", home))
        hook.chmod(0o755)
        self.records_a_commit()

    @unittest.skipUnless(os.environ.get("PLANAR_ORACLE"), "PLANAR_ORACLE is not set")
    def test_replacing_a_released_executable_in_place(self):
        shutil.copy(os.environ["PLANAR_ORACLE"], self.program)
        self.cli(self.directory, "setup-hooks", "--repo", self.repo, program=self.program)
        os.replace(shutil.copy(BINARY, self.root / "next"), self.program)
        self.records_a_commit()


if __name__ == "__main__":
    unittest.main()
