import json
from datetime import datetime, timezone
from pathlib import Path
import tempfile
import unittest

import snapshot


class ExportTest(unittest.TestCase):
    def test_history_and_orientation_use_the_same_export(self):
        time = "2026-12-01T00:00:00Z"
        rows = [dict(id=i, title="Work", updated=time, created=time, status=status,
                     next_step="Review", repos="[]", prs="[]")
                for i, status in enumerate(("active", "done"), 1)]
        event = dict(id=1, actor="unclaimed", commit_hash="abc", work_item_id=None,
                     time="2026-12-04T00:00:00Z", summary="change", repo="src", branch="main")
        link = dict(id=1, kind="doc", target="spec.md", added=time, work_item_id=2)
        data = dict(schema_version=1, work_items=rows, links=[link], events=[event])
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "snapshot.json"
            path.write_text(json.dumps(data), encoding="utf-8")
            items, events = snapshot.read_snapshot(path)
            at = datetime(2026, 12, 5, tzinfo=timezone.utc)
            view = snapshot.orient(items, events, at, 0, False, path)
            self.assertEqual([1], [item["id"] for item in view["work_items"]])
            self.assertEqual("stale", view["problems"][0]["kind"])
            self.assertEqual([event], view["unclaimed_commits"])
            self.assertEqual([], view["events"])
            self.assertEqual("spec.md", items[2]["links"][0]["target"])
            self.assertEqual(data, json.loads(path.read_text(encoding="utf-8")))
