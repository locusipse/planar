"""planar explorer: with a program standing in for the web page, and one run of the
real page, which needs Node and npm and is skipped unless PLANAR_EXPLORER_REPO
names a checkout of its repository. Every run has its own HOME."""
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import unittest
import urllib.request

from support import BINARY
from terminal import Terminal
from test_registry import Case

# A page that records how it was run, and ends as the test asks.
PAGE = """#!/bin/sh
{ printf '%s\\n' "$0" "$PLANAR_EXPLORER_PLANAR" "$PLANAR_HOME"; umask; printf '%s\\n' "$@"; } > "$PAGE_SAID"
exit "${PAGE_DOES:-0}"
"""

# A page that serves until it is ended. Not a shell: macOS's takes the terminal
# for its own, and the terminal's mode cannot be read afterwards.
SERVING = f"""#!{sys.executable}
import time
print("stand-in serves", flush=True)
time.sleep(30)
"""


class ExplorerCase(Case):
    def setUp(self):
        super().setUp()
        self.bin = self.root / "bin"
        self.bin.mkdir()
        self.said = self.root / "said"
        self.env.pop("PLANAR_EXPLORER", None)
        self.env.update(PATH=str(self.bin) + ":/usr/bin:/bin", PAGE_SAID=str(self.said))

    def page(self, folder, name="planar-explorer", text=PAGE):
        folder.mkdir(exist_ok=True)
        (folder / name).write_text(text)
        (folder / name).chmod(0o755)
        return folder / name


class ExplorerTest(ExplorerCase):
    def run_it(self, *args, program=BINARY, **env):
        return subprocess.run([program, "explorer", *args], cwd=self.root, env={**self.env, **env},
                              capture_output=True, text=True, timeout=60)

    def test_it_runs_the_page_with_the_options_and_ends_as_it_does(self):
        page = self.page(self.bin)
        before = os.umask(0o022)
        self.addCleanup(os.umask, before)
        result = self.run_it("--port", "0", "--no-open", PAGE_DOES="3")
        self.assertEqual((result.returncode, result.stdout, result.stderr), (3, "", ""))
        said = self.said.read_text().splitlines()
        self.assertEqual(said[:3], [str(page), str(BINARY), str(self.home)])
        self.assertEqual(int(said[3], 8), 0o022)
        self.assertEqual(said[4:], ["--port", "0", "--no-open"])
        self.assertFalse(self.home.exists())

    def test_a_planar_the_person_named_stays(self):
        self.page(self.bin)
        self.assertEqual(self.run_it(PLANAR_EXPLORER_PLANAR="/opt/other/planar").returncode, 0)
        self.assertEqual(self.said.read_text().splitlines()[1], "/opt/other/planar")

    def test_the_named_program_comes_first_then_the_one_beside_planar_then_path(self):
        planar = self.root / "beside" / "planar"
        planar.parent.mkdir()
        shutil.copy2(BINARY, planar)
        on_path = self.page(self.bin)
        beside = self.page(planar.parent)
        named = self.page(self.root / "named", "page")
        for expected, env in ((named, {"PLANAR_EXPLORER": str(named)}), (beside, {}), (on_path, {})):
            with self.subTest(str(expected)):
                if expected == on_path:
                    beside.unlink()
                result = self.run_it(program=planar, **env)
                self.assertEqual((result.returncode, result.stderr), (0, ""))
                self.assertEqual(self.said.read_text().splitlines()[:2], [str(expected), str(planar)])

    def test_a_linked_planar_finds_the_one_beside_the_real_program_first(self):
        planar = self.root / "real" / "planar"
        planar.parent.mkdir()
        shutil.copy2(BINARY, planar)
        link = self.root / "link" / "planar"
        link.parent.mkdir()
        link.symlink_to(planar)
        beside_real = self.page(planar.parent)
        self.page(self.bin)
        for beside_link in (False, True):
            with self.subTest(beside_link=beside_link):
                if beside_link:
                    self.page(link.parent)
                result = self.run_it(program=link)
                self.assertEqual((result.returncode, result.stderr), (0, ""))
                self.assertEqual(self.said.read_text().splitlines()[0], str(beside_real))

    def test_without_the_program_it_says_what_is_missing(self):
        planar = self.root / "alone" / "planar"
        planar.parent.mkdir()
        shutil.copy2(BINARY, planar)
        result = self.run_it(program=planar)
        self.assertEqual((result.returncode, result.stdout), (1, ""))
        why, name = result.stderr.splitlines()
        self.assertIn("there is no planar-explorer beside planar or on PATH", why)
        self.assertIn("set PLANAR_EXPLORER to it", why)
        self.assertEqual(name, "error: planar: ExplorerUnavailable")
        # A program that was named is not replaced by another.
        self.page(self.bin)
        result = self.run_it("--json", program=planar, PLANAR_EXPLORER=str(self.root / "gone"))
        self.assertEqual(result.returncode, 1)
        self.assertIn(f"PLANAR_EXPLORER names {self.root}/gone", result.stderr)
        self.assertEqual(json.loads(result.stdout), {"version": 1, "error": "ExplorerUnavailable"})
        self.assertFalse(self.said.exists())

    def test_a_ledger_is_refused(self):
        self.page(self.bin)
        for flag in ("--directory", "--database", "--ledger"):
            self.refused("LedgerNotAllowed", "explorer", flag, "a")
        self.assertFalse(self.said.exists())

    def test_ctrl_c_and_sigterm_end_the_page_and_leave_the_terminal(self):
        self.page(self.bin, text=SERVING)
        for sent in (signal.SIGINT, signal.SIGTERM):
            with self.subTest(sent.name):
                # A controlling terminal is gone once its program ends, so its
                # mode is read only for SIGTERM.
                screen = Terminal([BINARY, "explorer"], self.root, self.env,
                                  controlling=sent == signal.SIGINT)
                self.addCleanup(screen.close)
                screen.wait_for("stand-in serves")
                if sent == signal.SIGINT:
                    screen.send("\x03")
                else:
                    screen.process.send_signal(sent)
                # The page is planar's own process: nothing is left beside it.
                self.assertEqual(screen.exit(timeout=15), -sent)
                if sent == signal.SIGTERM:
                    self.assertTrue(screen.restored())


@unittest.skipUnless(os.environ.get("PLANAR_EXPLORER_REPO"), "PLANAR_EXPLORER_REPO names no checkout of the web page")
class RealPageTest(ExplorerCase):
    """The page is built from the checkout's HEAD in a temporary folder, with
    npm's cache of this machine."""

    @classmethod
    def setUpClass(cls):
        temp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(temp.cleanup)
        cls.built = Path(temp.name).resolve()
        archive = subprocess.run(["git", "-C", os.environ["PLANAR_EXPLORER_REPO"], "archive", "HEAD"],
                                 capture_output=True, check=True, timeout=60).stdout
        subprocess.run(["tar", "-x", "-C", cls.built], input=archive, check=True, timeout=60)
        cache = os.environ.get("npm_config_cache") or str(Path.home() / ".npm")
        env = {**os.environ, "HOME": str(cls.built), "npm_config_cache": cache}
        for step in (["ci", "--no-audit", "--no-fund"], ["run", "build"]):
            subprocess.run(["npm", *step], cwd=cls.built, env=env, capture_output=True, check=True, timeout=600)

    def test_the_page_shows_the_map_of_this_home(self):
        (self.bin / "planar-explorer").symlink_to(self.built / "dist/src/main.js")
        (self.bin / "node").symlink_to(shutil.which("node"))
        self.tell("game")
        for sent in (signal.SIGINT, signal.SIGTERM):
            with self.subTest(sent.name):
                screen = Terminal([BINARY, "explorer", "--port", "0", "--no-open"], self.root, self.env,
                                  controlling=sent == signal.SIGINT)
                self.addCleanup(screen.close)
                screen.wait_for("(Ctrl-C stops it)")
                url = re.search(r"http://127\.0\.0\.1:\d+/", screen.text).group()
                with urllib.request.urlopen(url + "api/map", timeout=30) as response:
                    self.assertEqual([p["id"] for p in json.load(response)["projects"]], ["game"])
                if sent == signal.SIGINT:
                    screen.send("\x03")
                else:
                    screen.process.send_signal(sent)
                self.assertEqual(screen.exit(timeout=15), 0)
                if sent == signal.SIGTERM:
                    self.assertTrue(screen.restored())
