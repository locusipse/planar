"""TEST-1, TEST-2 and TEST-4g of proposal 0003 (P-55): the CLI lines in the
ledger plugin parse, no plugin file names a private path or a lease command,
and the resolution block of references/cli.md picks the right ledger flag."""

import os
from pathlib import Path
import subprocess
import tempfile
import unittest

from evals.ledger import support

FORBIDDEN = ("ledger.db", "sqlite3", ".ledger/", "scripts/ledger.py", "hooks/", "post-commit",
             "planar claim", "planar renew", "planar release", "planar complete")


class CliLinesParse(unittest.TestCase):
    """TEST-1: every planar line in a skill or reference is a valid command line."""

    @classmethod
    def setUpClass(cls) -> None:
        cls.fixture = support.Fixture()

    @classmethod
    def tearDownClass(cls) -> None:
        cls.fixture.close()

    def test_lines_exist(self) -> None:
        self.assertTrue(support.cli_lines(), "no planar lines found: is LEDGER_PLUGIN_DIR right?")

    def test_every_line_parses(self) -> None:
        for path, line in support.cli_lines():
            with self.subTest(file=str(path.relative_to(support.ROOT)), line=line):
                result = support.run(self.fixture.copy(), self.fixture.fill(line), cwd=self.fixture.repo)
                self.assertNotEqual(result.returncode, 2, result.stderr)

    def test_a_wrong_flag_is_caught(self) -> None:
        """The check fails on a flag the CLI lacks, so a renamed flag cannot slip through."""
        args = self.fixture.fill("planar update <ITEM> --next-step <STEP>")
        self.assertEqual(support.run(self.fixture.copy(), args).returncode, 2)

    def test_an_unknown_placeholder_is_refused(self) -> None:
        with self.assertRaises(KeyError):
            self.fixture.fill("planar update <NOPE>")


class NoPrivatePath(unittest.TestCase):
    """TEST-2: no plugin file reaches past the public CLI, and no skill holds a lease."""

    def test_no_forbidden_text(self) -> None:
        for path in sorted(p for p in support.PLUGIN.rglob("*") if p.is_file() and p.name != "LICENSE"):
            text = path.read_text()
            for needle in FORBIDDEN:
                with self.subTest(file=str(path.relative_to(support.ROOT)), needle=needle):
                    self.assertNotIn(needle, text)

    def test_commands_only_in_fenced_blocks(self) -> None:
        for path in support.markdown_files():
            inside = False
            for number, line in enumerate(path.read_text().splitlines(), 1):
                if line.lstrip().startswith("```"):
                    inside = not inside
                elif not inside:
                    with self.subTest(file=str(path.relative_to(support.ROOT)), line=number):
                        self.assertFalse(line.strip().startswith("planar "), line)


class Resolve(unittest.TestCase):
    """TEST-4g: the resolution block of references/cli.md, run as written."""

    @classmethod
    def setUpClass(cls) -> None:
        blocks = [lines for lang, info, lines in support.fenced_blocks(support.PLUGIN / "references/cli.md")
                  if lang == "sh" and info == "resolve"]
        if len(blocks) != 1:
            raise AssertionError(f"references/cli.md needs exactly one sh resolve block, found {len(blocks)}")
        cls.script = "\n".join(blocks[0])
        cls.tmp = tempfile.TemporaryDirectory()
        cls.dir = Path(cls.tmp.name) / "ledger"
        cls.dir.mkdir()
        cls.file = Path(cls.tmp.name) / "ledger.sqlite"
        cls.file.write_bytes(b"")

    @classmethod
    def tearDownClass(cls) -> None:
        cls.tmp.cleanup()

    def resolve(self, **env: str) -> list[str]:
        base = {k: v for k, v in os.environ.items() if k not in ("PLANAR_LEDGER", "PLANAR_BIN")}
        out = subprocess.run(["sh", "-c", self.script], capture_output=True, text=True,
                             env={**base, **env}, check=True)
        return out.stdout.splitlines()

    def test_directory(self) -> None:
        self.assertEqual(self.resolve(PLANAR_LEDGER=str(self.dir), PLANAR_BIN=support.planar_bin())[0], "--directory")

    def test_database_file(self) -> None:
        self.assertEqual(self.resolve(PLANAR_LEDGER=str(self.file), PLANAR_BIN=support.planar_bin())[0], "--database")

    def test_unset(self) -> None:
        self.assertEqual(self.resolve(PLANAR_BIN=support.planar_bin())[0], "unset")

    def test_missing_path_is_unset(self) -> None:
        self.assertEqual(self.resolve(PLANAR_LEDGER=str(self.dir / "nope"))[0], "unset")

    def test_bin(self) -> None:
        self.assertEqual(self.resolve(PLANAR_BIN=support.planar_bin())[1], support.planar_bin())

    def test_bin_missing(self) -> None:
        self.assertEqual(self.resolve(PLANAR_BIN=str(self.dir / "no-such-planar"))[-1], "missing")


if __name__ == "__main__":
    unittest.main()
