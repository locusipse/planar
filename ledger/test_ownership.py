from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest

import ownership
import store


def action(command, holder, generation=None):
    return SimpleNamespace(
        command=command,
        item=1,
        holder=holder,
        generation=generation,
        seconds=5,
        note="handoff",
    )


class OwnershipTest(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.directory = Path(scratch.name)
        with store.transaction(self.directory) as db:
            for title in ("A", "B", "C"):
                store.change_item(db, None, title, None, "start", [], [])

    def test_racing_claims_and_fencing_across_expiry(self):
        at = datetime(2026, 12, 1, tzinfo=timezone.utc)

        def attempt(name):
            with store.transaction(self.directory) as db:
                try:
                    return ownership.transition(db, action("claim", name), at)["holder"]
                except ValueError:
                    return None

        with ThreadPoolExecutor(max_workers=2) as pool:
            winners = list(filter(None, pool.map(attempt, ("first", "second"))))
        self.assertEqual(1, len(winners))
        with store.transaction(self.directory) as db:
            later = at + timedelta(seconds=5)
            ownership.transition(db, action("claim", "next"), later)
            for verb in ("renew", "complete", "release"):
                with self.assertRaises(ValueError):
                    ownership.transition(db, action(verb, winners[0], 1), later)
            with self.assertRaises(ValueError):
                ownership.guard(db, 1, None, None, store.snapshot.stamp(later))
            ownership.transition(db, action("complete", "next", 2), later)
            self.assertEqual("done", store.item(db, 1)["status"])
            self.assertEqual("handoff", store.item(db, 1)["next_step"])

    def test_dependency_closure_cycles_and_external_references(self):
        with store.transaction(self.directory) as db:
            for src, dst, home in [(1, 2, ""), (2, 3, ""), (3, 1, "remote")]:
                ownership.edge(db, SimpleNamespace(item=src, target=dst, home=home))
            self.assertEqual(
                [("", 2), ("", 3), ("remote", 1)],
                [(r["home"], r["target"]) for r in ownership.dependencies(db, 1)],
            )
            with self.assertRaises(ValueError):
                ownership.edge(db, SimpleNamespace(item=3, target=1, home=""))
            self.assertEqual(3, len(store.export_data(db)["edges"]))
