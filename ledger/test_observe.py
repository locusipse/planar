import json
import os
from pathlib import Path
import subprocess
import unittest

from observe_cases import ObserveCases

CLI = Path(__file__).with_name("planar")


class PythonObserveTest(ObserveCases, unittest.TestCase):
    def setUp(self):
        super().setUp()
        self.env = dict(os.environ)
        self.directory = self.root / "ledger"

    def run_cli(self, *args, fail=False):
        result = subprocess.run(
            [CLI, "--directory", self.directory, "--json", *map(str, args)],
            capture_output=True, text=True, timeout=60, env=self.env,
        )
        if fail:
            self.assertNotEqual(result.returncode, 0)
            return result.stderr
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout) if result.stdout.strip() else None


if __name__ == "__main__":
    unittest.main()
