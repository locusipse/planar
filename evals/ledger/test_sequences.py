"""TEST-4 of proposal 0003 (P-55): the command sequence each skill prescribes,
run on a scratch ledger and repository. The lines are taken from the skills
themselves, so a test fails when a skill's line no longer gives the result.
This checks the commands, not whether a model follows them; the live smoke
on each host (TEST-5, TEST-6) checks that."""

import json
from pathlib import Path
import shlex
import unittest

from evals.ledger import support


def skill_line(skill: str, prefix: str) -> str:
    """The one planar line of a skill that starts with prefix."""
    path = support.PLUGIN / "skills" / skill / "SKILL.md"
    lines = [line for p, line in support.cli_lines() if p == path and line.startswith(prefix)]
    if len(lines) != 1:
        raise AssertionError(f"{skill}: expected one line starting {prefix!r}, found {lines}")
    return lines[0]


def run_line(ledger: Path, line: str, **values: str) -> dict:
    """Run a skill's line with the given placeholder values; return its JSON."""
    args = shlex.split(support.PLACEHOLDER.sub(lambda m: shlex.quote(values[m.group(1)]), line))[1:]
    result = support.run(ledger, args)
    if result.returncode != 0:
        raise AssertionError(f"{line}: exit {result.returncode}: {result.stderr}")
    return json.loads(result.stdout)


def snapshot(ledger: Path, out: Path) -> dict:
    """The ledger's export, without the time it was taken."""
    result = support.run(ledger, ["export", "--out", str(out)])
    if result.returncode != 0:
        raise AssertionError(result.stderr)
    data = json.loads(out.read_text())
    data.pop("exported", None)
    return data


class Orient(unittest.TestCase):
    """TEST-4a: orient lists the item and the unclaimed commit, and writes nothing."""

    def setUp(self) -> None:
        self.fixture = support.Fixture()
        self.addCleanup(self.fixture.close)

    def test_orient(self) -> None:
        ledger = self.fixture.copy()
        before = snapshot(ledger, self.fixture.tmp / "before.json")
        data = run_line(ledger, skill_line("orient", "planar orient --offline"))
        items = {item["id"]: item for item in data["work_items"]}
        self.assertEqual(items[1]["next_step"], "review")
        self.assertEqual([c["commit_hash"] for c in data["unclaimed_commits"]], [self.fixture.commit])
        self.assertEqual(snapshot(ledger, self.fixture.tmp / "after.json"), before)

    def test_every_orient_line_reads_only(self) -> None:
        ledger = self.fixture.copy()
        before = snapshot(ledger, self.fixture.tmp / "before.json")
        path = support.PLUGIN / "skills/orient/SKILL.md"
        for _p, line in (x for x in support.cli_lines() if x[0] == path):
            run_line(ledger, line, N="3")
        self.assertEqual(snapshot(ledger, self.fixture.tmp / "after.json"), before)


class History(unittest.TestCase):
    """TEST-4e: a search folds case, including outside ASCII, and writes nothing."""

    def setUp(self) -> None:
        self.fixture = support.Fixture()
        self.addCleanup(self.fixture.close)
        self.ledger = self.fixture.copy()
        for args in (["new", "Second", "--next", "x"], ["event", "migración del esquema", "--item", "2"]):
            result = support.run(self.ledger, args)
            self.assertEqual(result.returncode, 0, result.stderr)

    def summaries(self, data: dict) -> list[str]:
        return [event["summary"] for event in data["events"]]

    def test_search_folds_case(self) -> None:
        data = run_line(self.ledger, skill_line("history", "planar history --search"), TEXT="MIGRACIÓN")
        self.assertIn("migración del esquema", self.summaries(data))

    def test_search_does_not_fold_accents(self) -> None:
        """The skill tells the operator this; the test pins the behaviour it describes."""
        data = run_line(self.ledger, skill_line("history", "planar history --search"), TEXT="migracion")
        self.assertNotIn("migración del esquema", self.summaries(data))

    def test_item_scope(self) -> None:
        data = run_line(self.ledger, skill_line("history", "planar history --item <ITEM> --search"),
                        ITEM="1", TEXT="migración")
        self.assertEqual(self.summaries(data), [])

    def test_every_history_line_reads_only(self) -> None:
        before = snapshot(self.ledger, self.fixture.tmp / "before.json")
        path = support.PLUGIN / "skills/history/SKILL.md"
        for _p, line in (x for x in support.cli_lines() if x[0] == path):
            run_line(self.ledger, line, ITEM="2", TEXT="esquema")
        self.assertEqual(snapshot(self.ledger, self.fixture.tmp / "after.json"), before)


if __name__ == "__main__":
    unittest.main()
