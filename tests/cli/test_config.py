"""planar config, as other programs use it. This pins the contract in
docs/guides/settings.md: commands, JSON members and exit codes. Every run has
its own HOME."""
import json
import os
import subprocess
import unittest

from support import BINARY, expect
from terminal import Terminal
from test_registry import Case

WRITTEN = """# kept
note = "mine" # an unknown key
"""


class ConfigTest(Case):
    def setUp(self):
        super().setUp()
        self.env.pop("PLANAR_EXPLORER", None)
        self.file = self.home / "config.toml"
        self.page = self.root / "page"
        self.page.write_text("#!/bin/sh\necho stand-in ran\n")
        self.page.chmod(0o755)

    def config(self, *args, **env):
        return subprocess.run([BINARY, "config", *map(str, args)], cwd=self.root, env={**self.env, **env},
                              stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60)

    def agreed(self, answer):
        """set as a person at a terminal, who types the answer."""
        screen = Terminal([BINARY, "config", "set", "explorer", str(self.page)], self.root, self.env)
        screen.wait_for("Type yes:")
        screen.send(answer + "\r")
        return screen.process.wait(timeout=60)

    def write(self, text):
        self.home.mkdir(exist_ok=True)
        self.file.write_text(text)

    def test_the_contract_of_the_listing(self):
        result = self.config("list", "--json", PLANAR_EXPLORER="page")
        self.assertEqual((result.returncode, result.stderr), (0, ""))
        expect(self, "config.json", json.loads(result.stdout), self.root)
        self.assertFalse(self.home.exists())

    def test_with_nobody_there_a_widening_setting_is_not_set(self):
        result = self.config("set", "explorer", self.page)
        self.assertEqual(result.returncode, 4, result.stderr)
        self.assertIn(f"planar config set explorer {self.page}", result.stderr)
        self.assertFalse(self.home.exists())

    def test_a_person_sets_it_and_the_rest_of_the_file_stays(self):
        self.write(WRITTEN)
        self.assertEqual(self.agreed("no"), 1)
        self.assertEqual(self.file.read_text(), WRITTEN)
        self.assertEqual(self.agreed("yes"), 0)
        self.assertEqual(self.file.read_text(), WRITTEN + f'explorer = "{self.page}"\n')
        ran = subprocess.run([BINARY, "explorer"], cwd=self.root, env=self.env, capture_output=True, text=True, timeout=60)
        self.assertEqual(ran.stdout, "stand-in ran\n", ran.stderr)

    def test_a_refused_value_changes_nothing(self):
        for name, value in (("explorer", "page"), ("explorer", self.root), ("nothing", self.page)):
            result = self.config("set", name, value)
            self.assertEqual(result.returncode, 1, (name, value, result.stderr))
            self.assertIn("nothing was changed", result.stderr)
        self.assertFalse(self.home.exists())

    def test_check(self):
        self.assertEqual(self.config("check").returncode, 0)
        self.write('explorer = "gone"\nnew = 1\n')
        result = self.config("check", "--json")
        self.assertEqual(result.returncode, 1, result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual(([p["name"] for p in report["problems"]], report["unknown"]), (["explorer"], ["new"]))
        ran = subprocess.run([BINARY, "explorer"], cwd=self.root, env=self.env, capture_output=True, text=True, timeout=60)
        self.assertEqual(ran.returncode, 1)
        self.assertIn("see planar config check", ran.stderr)
        # A file that cannot be read is not exit 2, which says the command is not known.
        self.write('a = """\n')
        self.assertEqual(self.config("list").returncode, 1)

    def test_a_ledger_is_refused(self):
        result = self.config("list", "--directory", self.root)
        self.assertEqual(result.returncode, 1)
        self.assertIn("LedgerNotAllowed", result.stderr)


if __name__ == "__main__":
    unittest.main()
