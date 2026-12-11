"""TEST-3 of proposal 0003 (P-55): the planar plugin's manifests, its
marketplace entry and the form of its skills."""

import json
import re
import unittest

from evals.ledger import support

HOST_PARAGRAPH = (
    "Before acting, select the host. On Claude Code, read\n"
    "`${CLAUDE_PLUGIN_ROOT}/references/hosts.md`. On Codex, use this discovered\n"
    "installed skill file's directory and read `../../references/hosts.md` relative\n"
    "to it."
)
FRONT = re.compile(r"\A---\nname: (\S+)\ndescription: \"([^\"\n]+)\"\n---\n")


def load(path):
    return json.loads(path.read_text())


class Manifests(unittest.TestCase):
    def setUp(self) -> None:
        self.claude = load(support.PLUGIN / ".claude-plugin/plugin.json")
        self.portable = load(support.PLUGIN / "plugin.json")

    def test_same_identity(self) -> None:
        portable = {k: v for k, v in self.portable.items() if k != "$schema"}
        self.assertEqual(self.claude, portable)
        self.assertIn("$schema", self.portable)

    def test_fields(self) -> None:
        self.assertEqual(set(self.claude), {"name", "version", "description", "author", "repository", "license"})
        self.assertRegex(self.claude["version"], r"^\d+\.\d+\.\d+$")

    def test_marketplace_entry(self) -> None:
        catalog = load(support.ROOT / ".claude-plugin/marketplace.json")
        entries = [p for p in catalog["plugins"] if p["name"] == self.claude["name"]]
        self.assertEqual(len(entries), 1)
        self.assertEqual(entries[0]["source"], "./" + str(support.PLUGIN.relative_to(support.ROOT)))

    def test_host_contract_exists(self) -> None:
        self.assertTrue((support.PLUGIN / "references/hosts.md").is_file())


class SkillForm(unittest.TestCase):
    def test_each_skill(self) -> None:
        name = load(support.PLUGIN / ".claude-plugin/plugin.json")["name"]
        for skill in sorted(support.PLUGIN.glob("skills/*/SKILL.md")):
            text = skill.read_text()
            with self.subTest(skill=skill.parent.name):
                match = FRONT.match(text)
                self.assertIsNotNone(match, "front matter must be name, then one quoted description")
                self.assertEqual(match.group(1), skill.parent.name)
                self.assertTrue(match.group(2).startswith(f"{name.capitalize()} plugin: "), match.group(2))
                self.assertTrue(match.group(2).endswith(f"as /{name}:{skill.parent.name}."), match.group(2))
                self.assertIn(HOST_PARAGRAPH, text)
                self.assertRegex(text, r"\nImplements [^\n]*PRD-R\d+[^\n]*TS-\d+")


if __name__ == "__main__":
    unittest.main()
