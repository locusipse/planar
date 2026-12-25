"""Repository tracking, the scan and facts, run on the executable."""
import json
import os
import subprocess
import unittest

from observe_cases import ObserveCases
from support import BINARY, expect


class ObserveTest(ObserveCases, unittest.TestCase):
    def setUp(self):
        super().setUp()
        self.env = dict(os.environ)
        self.directory = self.root / "ledger"

    def run_cli(self, *args, fail=False):
        result = subprocess.run([BINARY, "--directory", self.directory, "--json", *map(str, args)],
                                capture_output=True, text=True, timeout=60, env=self.env)
        if fail:
            self.assertNotEqual(result.returncode, 0)
            return result.stderr
        self.assertEqual(result.returncode, 0, result.stderr)
        try:
            return json.loads(result.stdout) if result.stdout.strip() else None
        except ValueError:  # setup-hooks prints a line of text
            return result.stdout

    def test_scan_facts_and_orient_output(self):
        self.tracked()
        self.run_cli("sync")
        self.commit("seen once")
        self.assertEqual(self.run_cli("sync")["recorded"], 1)
        self.assertEqual(self.run_cli("sync")["recorded"], 0)
        self.run_cli("fact", "set", "k/v", "a", "--source", "one")
        self.run_cli("fact", "set", "k/v", "b", "--source", "two", "--observed")
        for name, args in (("facts", ("facts",)), ("drift", ("facts", "--drift")),
                           ("repo-list", ("repo", "list")), ("scan-orient", ("orient", "--offline"))):
            expect(self, f"{name}.json", self.run_cli(*args), self.root)
        for name, args in (("facts", ("facts",)), ("repo-list", ("repo", "list")),
                           ("sync", ("sync",)), ("scan-orient", ("orient", "--offline"))):
            text = subprocess.run([BINARY, "--directory", self.directory, *args],
                                  capture_output=True, text=True, env=self.env).stdout
            expect(self, f"{name}.txt", text, self.root)


if __name__ == "__main__":
    unittest.main()
