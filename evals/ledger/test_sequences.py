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

    def test_orient_scans_tracked_repositories_and_lists_drift(self) -> None:
        """The scan inside orient records a new commit; drift is listed; no work item changes."""
        ledger = self.fixture.copy()
        for args in (["repo", "add", str(self.fixture.repo)], ["sync"]):
            self.assertEqual(support.run(ledger, args).returncode, 0)
        support.git(self.fixture.repo, "commit", "-q", "--allow-empty", "-m", "second commit")
        sha = support.git(self.fixture.repo, "rev-parse", "HEAD")
        for args in (["fact", "set", "repo/x/visibility", "private", "--source", "workspace.toml"],
                     ["fact", "set", "repo/x/visibility", "public", "--source", "github", "--observed"]):
            self.assertEqual(support.run(ledger, args).returncode, 0)
        items_before = run_line(ledger, "planar list --all")
        data = run_line(ledger, skill_line("orient", "planar orient --offline"))
        self.assertIn(sha, [c["commit_hash"] for c in data["unclaimed_commits"]])
        self.assertEqual([d["key"] for d in data["drift"]], ["repo/x/visibility"])
        self.assertEqual(run_line(ledger, "planar list --all"), items_before)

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


def skill_git_lines(skill: str) -> list[str]:
    """The git lines of a skill's sh blocks, in order."""
    path = support.PLUGIN / "skills" / skill / "SKILL.md"
    return [line.strip() for lang, _i, lines in support.fenced_blocks(path) if lang == "sh"
            for line in lines if line.strip().startswith("git ")]


class Commit(unittest.TestCase):
    """TEST-4b: a commit is recorded once, attributed to the host's actor and attached."""

    def setUp(self) -> None:
        self.fixture = support.Fixture()
        self.addCleanup(self.fixture.close)
        self.ledger = self.fixture.copy()

    def read_commit(self) -> dict[str, str]:
        """Run the skill's git reads in the repository, as step 3 says."""
        outputs = [support.git(self.fixture.repo, *shlex.split(line)[1:]) for line in skill_git_lines("commit")]
        self.assertEqual(len(outputs), 4, "the commit skill reads top level, hash, branch and subject")
        return dict(zip(("REPO", "COMMIT", "BRANCH", "SUBJECT"), outputs))

    def claim(self, values: dict[str, str]) -> None:
        values = {**values, "ITEM": "1", "ACTOR": "claude", "STEP": "open PR"}
        run_line(self.ledger, skill_line("commit", "planar record-commit --repo <REPO> --commit <COMMIT> --branch"), **values)
        run_line(self.ledger, skill_line("commit", "planar attribute <ITEM> <COMMIT> --repo <REPO> --actor <ACTOR> --next"), **values)

    def events_for(self, commit: str) -> list[dict]:
        data = run_line(self.ledger, "planar history --item 1")
        return [e for e in data["events"] if e["commit_hash"] == commit]

    def test_no_hook(self) -> None:
        support.git(self.fixture.repo, "commit", "-q", "--allow-empty", "-m", "second commit")
        values = self.read_commit()
        self.assertEqual(values["SUBJECT"], "second commit")
        self.claim(values)
        self.claim(values)
        events = self.events_for(values["COMMIT"])
        self.assertEqual(len(events), 1, events)
        self.assertEqual((events[0]["actor"], events[0]["work_item_id"]), ("claude", 1))
        item = run_line(self.ledger, "planar history --item 1")["work_items"][0]
        self.assertEqual(item["next_step"], "open PR")

    def test_hook_already_recorded(self) -> None:
        values = self.read_commit()
        self.assertEqual(values["COMMIT"], self.fixture.commit)
        self.claim(values)
        events = self.events_for(self.fixture.commit)
        self.assertEqual(len(events), 1, events)
        self.assertEqual(events[0]["actor"], "claude")

    def test_detached_head(self) -> None:
        support.git(self.fixture.repo, "checkout", "-q", "--detach")
        values = self.read_commit()
        self.assertEqual(values["BRANCH"], "")
        line = skill_line("commit", "planar record-commit --repo <REPO> --commit <COMMIT> --subject")
        run_line(self.ledger, line, **values)


class Item(unittest.TestCase):
    """TEST-4c and TEST-4f: an item is created, linked, blocked and closed; a held one is left alone."""

    def setUp(self) -> None:
        self.fixture = support.Fixture()
        self.addCleanup(self.fixture.close)

    def test_track(self) -> None:
        ledger = self.fixture.tmp / "empty"
        ledger.mkdir()
        url = "https://github.com/locusipse/planar/pull/1"
        item = run_line(ledger, skill_line("item", "planar new <TITLE> --next <STEP> --repo"),
                        TITLE="Ledger skills", STEP="write the spec", REPO=str(self.fixture.repo), URL=url)
        self.assertEqual(item, 1)
        run_line(ledger, skill_line("item", "planar link"), ITEM="1", TARGET=url, KIND="pr")
        run_line(ledger, skill_line("item", "planar update <ITEM> --status <STATUS> --next"),
                 ITEM="1", STATUS="blocked", STEP="wait for review")
        run_line(ledger, skill_line("item", "planar update <ITEM> --status done"), ITEM="1")
        items = run_line(ledger, skill_line("item", "planar list --all"))["work_items"]
        self.assertEqual(len(items), 1)
        self.assertEqual((items[0]["status"], items[0]["next_step"]), ("done", "wait for review"))
        self.assertEqual(items[0]["repos"], [str(self.fixture.repo)])
        self.assertEqual([(l["kind"], l["target"]) for l in items[0]["links"]], [("pr", url)])
        # planar list leaves done items out; the skill's plain list line says so.
        self.assertEqual(run_line(ledger, "planar list")["work_items"], [])

    def test_held_item(self) -> None:
        ledger = self.fixture.copy()
        held = support.run(ledger, ["claim", "1", "--holder", "other", "--seconds", "900"])
        self.assertEqual(held.returncode, 0, held.stderr)
        line = skill_line("item", "planar update <ITEM> --status done")
        result = support.run(ledger, self.fixture.fill(line))
        self.assertEqual(result.returncode, 1)
        self.assertTrue(result.stderr.startswith("error: planar: "), result.stderr)
        # The holder, read with the history line of references/cli.md.
        holder = run_line(ledger, "planar history --item <ITEM>", ITEM="1")
        self.assertEqual(holder["work_items"][0]["claim"]["holder"], "other")


class Handoff(unittest.TestCase):
    """TEST-4d: a transfer freezes the item at its old home; accepting twice gives one item."""

    def setUp(self) -> None:
        self.fixture = support.Fixture()
        self.addCleanup(self.fixture.close)

    def test_transfer_and_accept(self) -> None:
        source, dest = self.fixture.copy(), self.fixture.other
        home = run_line(dest, skill_line("handoff", "planar home"))
        packet = self.fixture.tmp / "scratch" / "packet.json"
        packet.parent.mkdir()
        run_line(source, skill_line("handoff", "planar transfer"), ITEM="1", HOME=home, FILE=str(packet))
        self.assertTrue(packet.is_file())
        for ledger in (source, dest):
            self.assertFalse(packet.resolve().is_relative_to(ledger.resolve()))
        accept = skill_line("handoff", "planar accept")
        first = run_line(dest, accept, FILE=str(packet))
        self.assertEqual(run_line(dest, accept, FILE=str(packet)), first)
        frozen = support.run(source, ["update", "1", "--next", "x"])
        self.assertEqual(frozen.returncode, 1)
        self.assertIn("AuthorityTransferred", frozen.stderr)

    def test_packet_inside_ledger_is_refused(self) -> None:
        source = self.fixture.copy()
        result = support.run(source, self.fixture.fill("planar transfer <ITEM> --to <HOME> --out <FILE>")[:-1]
                             + [str(source / "packet.json")])
        self.assertEqual(result.returncode, 1)
        self.assertIn("PacketInsideLedger", result.stderr)


if __name__ == "__main__":
    unittest.main()
