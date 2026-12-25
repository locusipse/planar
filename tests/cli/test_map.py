"""planar map: the screen in a pseudo-terminal, with a program standing in for
forma, and the plain lines without a terminal. No forma is needed and every run
has its own HOME."""
import json
from pathlib import Path
import shutil
import signal
import sqlite3
import unittest

from support import BINARY
from terminal import Terminal
from test_registry import Case

# A forma that records how it was run, and does what the test asks for.
FORMA = """#!/bin/sh
printf '%s\\n' "$@" >> "$FORMA_SAID"
umask >> "$FORMA_SAID"
case "$3" in
unknown) echo "forma: no project has the ID or name \\"$3\\"" >&2; exit 2 ;;
old) printf 'forma: unknown command "project"\\n\\nusage: forma <command>\\n' >&2; exit 2 ;;
serve) echo "stand-in serves"; exec sleep 30 ;;
*) printf 'stand-in shows %s, press Enter\\n' "$3"; read line ;;
esac
"""


class MapCase(Case):
    def setUp(self):
        super().setUp()
        self.bin = self.root / "bin"
        self.bin.mkdir()
        (self.bin / "forma").write_text(FORMA)
        (self.bin / "forma").chmod(0o755)
        self.said = self.root / "said"
        self.env.update(PATH=str(self.bin) + ":/usr/bin:/bin", FORMA_SAID=str(self.said))
        # git may be elsewhere than the two folders above.
        (self.bin / "git").symlink_to(shutil.which("git"))

    def screen(self, **options):
        screen = Terminal([BINARY, "map"], self.root, self.env, **options)
        self.addCleanup(screen.close)
        return screen

    def project(self, id):
        folder = self.root / "projects" / id
        folder.mkdir(parents=True)
        self.tell(id)

    def files(self):
        return {str(p): p.read_bytes() if p.is_file() else None for p in self.root.rglob("*") if p != self.said}


class PlainTest(MapCase):
    def test_it_prints_plain_lines_and_writes_nothing(self):
        app = self.repo("app")
        self.project("p1")
        self.ask("project", "repo", "set", "p1", "app", app)
        self.tell("p2", "lib=" + str(self.root / "gone"))
        self.ask("project", "tell-links", "p2", "--requires", "p1=3")
        self.ask("workspace", "add", "games")
        self.ask("workspace", "put", "games", "p1")
        self.assertEqual(self.planar("new", "Write it", "--next", "start", "--repo", app).returncode, 0)
        before = self.files()
        result = self.planar("map")
        self.assertEqual((result.returncode, result.stderr), (0, ""))
        self.assertEqual(result.stdout, f"""Workspace games
  p1
    Folder: {self.root}/projects/p1
    Repository: app {app}
In no workspace
  p2
    Folder: {self.root}/projects/p2 (missing)
    Repository: lib {self.root}/gone (missing)
Links
  p2 requires p1: 3 versions behind
In flight
  #1 [active] Write it
    Project: p1
    Next: start
""")
        self.ask("map")
        self.assertEqual(self.files(), before)
        self.assertFalse(self.said.exists())

    def test_json_is_the_whole_map(self):
        app = self.repo("app")
        gone = str(self.root / "gone")
        self.project("p1")
        self.ask("project", "repo", "set", "p1", "app", app)
        self.tell("p2", "lib=" + gone)
        for id in ("p3", "p4", "p5"):
            self.project(id)
        # p3 and p4 require each other.
        self.ask("project", "tell-links", "p3", "--requires", "p4=2", "--requires", "p5=unknown")
        self.ask("project", "tell-links", "p4", "--requires", "p3=0")
        self.ask("project", "tell-links", "p5", "--requires", "away=0,broken")
        self.ask("workspace", "add", "games")
        self.ask("workspace", "add", "idle")
        self.ask("workspace", "put", "games", "p1")
        for args in (("Write it", "--next", "start", "--repo", app),
                     ("Done", "--next", "no", "--status", "done", "--repo", app),
                     ("Loose", "--next", "any", "--status", "blocked")):
            self.assertEqual(self.planar("new", *args).returncode, 0)
        before = self.files()
        document = self.ask("map")
        self.assertEqual(self.files(), before)

        listed = self.ask("project", "list")
        self.assertEqual(list(document), ["version", "registry", "projects", "workspaces", "links", "items"])
        self.assertEqual((document["version"], document["registry"]), (1, listed["registry"]))
        projects = document["projects"]
        # Each project is what project show gives, and two members more.
        for project, known in zip(projects, listed["projects"], strict=True):
            shown = self.ask("project", "show", known["id"])
            self.assertEqual(project, {**shown["project"], "items": shown["items"],
                                       "folder_present": project["folder_present"], "state": project["state"]})
        self.assertEqual({p["id"]: (p["state"], p["folder_present"]) for p in projects},
                         {"p1": ("ok", True), "p2": ("gone", False), "p3": ("behind", True),
                          "p4": ("ok", True), "p5": ("broken", True)})
        self.assertEqual(document["workspaces"], self.ask("workspace", "list")["workspaces"])
        self.assertEqual([(link["from"], link["to"], link["state"]) for link in document["links"]],
                         [("p5", "away", "broken"), ("p3", "p4", "behind"),
                          ("p3", "p5", "unknown"), ("p4", "p3", "current")])
        self.assertEqual(document["links"][0], {"from": "p5", "to": "away", "name": None, "known": False,
                                                "versions_behind": 0, "resolves": False, "state": "broken"})
        self.assertEqual(document["items"], [
            {"id": 1, "status": "active", "title": "Write it", "next_step": "start",
             "repositories": [str(app)], "projects": [{"id": "p1", "name": ""}]},
            {"id": 3, "status": "blocked", "title": "Loose", "next_step": "any",
             "repositories": [], "projects": []},
        ])

    def test_a_ledger_is_refused_and_an_empty_home_left_absent(self):
        for args in (("--directory", "a"), ("--database", "b"), ("--ledger", "c")):
            self.refused("LedgerNotAllowed", "map", *args)
        result = self.planar("map", PLANAR_LEDGER="elsewhere")
        self.assertEqual((result.returncode, result.stderr), (0, ""))
        self.assertTrue(result.stdout.startswith("nothing registered\n"), result.stdout)
        self.assertIn("planar project add ID --folder PATH", result.stdout)
        self.assertFalse(self.home.exists())

    def test_an_older_ledger_is_read_and_not_migrated(self):
        self.home.mkdir()
        shutil.copyfile(Path(__file__).parent / "released/ledger.db", self.home / "ledger.db")
        before = self.files()
        result = self.planar("map")
        self.assertEqual((result.returncode, result.stderr), (0, ""))
        self.assertIn("In flight\n", result.stdout)
        # The registry that migration would make is not kept, so it has no ID to give.
        self.assertIsNone(self.ask("map")["registry"])
        self.assertEqual(self.files(), before)


class ScreenTest(MapCase):
    def open(self, id, **options):
        self.project(id)
        screen = self.screen(**options)
        screen.wait_for("planar map")
        screen.wait_for("[+ ok] " + id)
        return screen

    def leave(self, screen):
        screen.send("q")
        self.assertEqual(screen.exit(), 0)
        self.assertTrue(screen.restored())

    def test_it_hands_the_terminal_to_forma_and_reads_again(self):
        screen = self.open("p1")
        before = self.files()
        screen.send("o")
        screen.wait_for("stand-in shows p1, press Enter")
        screen.send("\r")
        screen.wait_for("[+ ok] p1")
        # The ID is one argument, and forma has the umask planar was given.
        said = self.said.read_text().split()
        self.assertEqual(said[:3], ["project", "open", "p1"])
        self.assertNotEqual(int(said[3], 8), 0o077)
        self.assertEqual(self.files(), before)

        self.project("p2")
        screen.pause()
        screen.send("r")
        screen.wait_for("[+ ok] p2")
        screen.send("\t")
        screen.send("\t")
        screen.wait_for("[In flight]")
        self.leave(screen)

    def test_an_interrupt_returns_from_forma_to_the_screen(self):
        screen = self.open("serve", controlling=True)
        screen.send("o")
        screen.wait_for("stand-in serves")
        screen.send("\x03")  # Ctrl-C, as the terminal sends it
        screen.wait_for("[+ ok] serve", timeout=15)  # well before the stand-in would end by itself
        screen.pause()
        screen.send("q")
        self.assertEqual(screen.exit(), 0)

    def test_it_says_why_a_project_cannot_be_opened(self):
        for id, why in (("unknown", 'no project has the ID or name "unknown"'),
                        ("old", 'unknown command "project"'), (None, "there is no forma on PATH")):
            with self.subTest(why):
                shutil.rmtree(self.home, ignore_errors=True)
                shutil.rmtree(self.root / "projects", ignore_errors=True)
                if id is None:
                    (self.bin / "forma").unlink()
                screen = self.open(id or "p1")
                screen.send("o")
                screen.wait_for(why)
                screen.pause()
                self.leave(screen)

    def test_a_damaged_database_shows_planars_error_and_q_restores_the_terminal(self):
        screen = self.open("p1")
        (self.home / "ledger.db").write_bytes(b"junk" * 1000)
        screen.send("r")
        screen.wait_for("error: planar: file is not a database; planar: Database")
        self.leave(screen)

    def test_a_busy_database_does_not_keep_the_person_from_leaving(self):
        screen = self.open("p1")
        holder = sqlite3.connect(self.home / "ledger.db", isolation_level=None)
        self.addCleanup(holder.close)
        holder.execute("BEGIN IMMEDIATE")
        screen.send("r")
        screen.send("q")
        self.assertEqual(screen.exit(timeout=8), 0)  # the wait for the database is 15 seconds
        self.assertTrue(screen.restored())

    def test_a_request_to_terminate_restores_the_terminal(self):
        screen = self.open("p1")
        screen.process.send_signal(signal.SIGTERM)  # the program this test started
        self.assertEqual(screen.exit(), 0)
        self.assertTrue(screen.restored())


if __name__ == "__main__":
    unittest.main()
