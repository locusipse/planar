"""Check migration discovery, legacy enrollment and all-or-nothing application."""
from contextlib import closing
from pathlib import Path
import sqlite3
import tempfile
import unittest
from unittest.mock import patch

import migrations


class MigrationTest(unittest.TestCase):
    def test_reject_invalid_catalog(self):
        for names in (["0001_one.up.sql"], ["0002_two.up.sql", "0002_two.down.sql"],
                      ["0001_one.up.sql", "0001_one.down.sql", "0001_two.up.sql", "0001_two.down.sql"]):
            with self.subTest(names=names), tempfile.TemporaryDirectory() as directory:
                for name in names:
                    (Path(directory) / name).write_text("SELECT 1;")
                with self.assertRaises(ValueError):
                    migrations.catalog(Path(directory))

    def test_failed_migration_rolls_back_schema_and_history(self):
        good = migrations.catalog()
        broken = migrations.Migration(good[-1].version + 1, "broken", "CREATE TABLE transient(x); SELECT missing;", "")
        with closing(sqlite3.connect(":memory:")) as db:
            db.execute("BEGIN IMMEDIATE")
            migrations.apply(db)
            db.commit()
            with patch.object(migrations, "catalog", return_value=[*good, broken]):
                with self.assertRaises(sqlite3.Error), db:
                    db.execute("BEGIN IMMEDIATE")
                    migrations.apply(db)
            self.assertEqual(db.execute("SELECT max(version) FROM _sqlx_migrations").fetchone(), (good[-1].version,))
            self.assertFalse(db.execute("SELECT name FROM sqlite_schema WHERE name='transient'").fetchone())
