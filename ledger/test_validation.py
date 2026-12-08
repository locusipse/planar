import json
from pathlib import Path
import subprocess
import sqlite3
import tempfile
import unittest


CLI = Path(__file__).with_name("planar")


class PublicInterfaceTest(unittest.TestCase):
    def setUp(self):
        root = tempfile.TemporaryDirectory()
        self.addCleanup(root.cleanup)
        self.root = Path(root.name)
        self.directory = self.root / "source"

    def cli(self, *args):
        return subprocess.run(
            [CLI, "--directory", self.directory, "--json", *args],
            capture_output=True,
            text=True,
            timeout=10,
        )

    def test_unreadable_timestamp_never_commits_to_an_imported_ledger(self):
        self.assertEqual(0, self.cli("new", "record", "--next", "step").returncode)
        path = self.root / "snapshot.json"
        self.assertEqual(0, self.cli("export", "--out", path).returncode)
        snapshot = json.loads(path.read_text())
        snapshot["work_items"][0]["updated"] = "unknown time"
        path.write_text(json.dumps(snapshot))
        self.directory = self.root / "target"
        self.assertNotEqual(0, self.cli("import", path).returncode)
        self.assertEqual([], json.loads(self.cli("list", "--all").stdout)["work_items"])

    def test_unrelated_database_is_refused_without_adding_tables(self):
        self.directory.mkdir()
        path = self.directory / "ledger.db"
        with sqlite3.connect(path) as db:
            db.execute("CREATE TABLE inventory(sku TEXT PRIMARY KEY)")
            db.execute("INSERT INTO inventory VALUES ('original')")
        result = self.cli("list")
        self.assertNotEqual(0, result.returncode)
        with sqlite3.connect(path) as db:
            self.assertEqual(
                [("inventory",)],
                db.execute(
                    "SELECT name FROM sqlite_schema WHERE type='table'"
                ).fetchall(),
            )
            self.assertEqual(
                [("original",)], db.execute("SELECT * FROM inventory").fetchall()
            )

    def test_history_search_matches_original_values(self):
        self.cli("event", 'He said "ready"')
        matches = json.loads(self.cli("history", "--search", 'said "ready"').stdout)
        self.assertEqual(1, len(matches["events"]))
        self.assertEqual(
            [],
            json.loads(self.cli("history", "--search", "work_item_id").stdout)[
                "events"
            ],
        )
