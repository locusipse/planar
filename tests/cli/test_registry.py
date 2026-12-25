"""The registry of projects and Planar's home, as other programs use them. This
pins the contract in docs/guides/registry.md: commands, JSON members, exit
codes and error codes. Every run has its own HOME."""
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest

from support import BINARY

GIT = ["git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
       "-c", "init.defaultBranch=main"]


class Case(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.home = self.root / "planar-home"
        self.env = {k: v for k, v in os.environ.items() if not k.startswith(("PLANAR_", "GIT_"))}
        self.env.update(HOME=str(self.root / "user"), PLANAR_HOME=str(self.home), GIT_CONFIG_NOSYSTEM="1")

    def planar(self, *args, cwd=None, **env):
        return subprocess.run([BINARY, *map(str, args)], cwd=cwd or self.root, env={**self.env, **env},
                              capture_output=True, text=True, timeout=60)

    def ask(self, *args, **options):
        result = self.planar(*args, "--json", **options)
        self.assertEqual((result.returncode, result.stderr), (0, ""), args)
        return json.loads(result.stdout)

    def refused(self, code, *args):
        """A failure: exit 1, the name on stderr, and with --json a document."""
        result = self.planar(*args, "--json")
        self.assertEqual(result.returncode, 1, (args, result.stderr))
        self.assertEqual(result.stderr.splitlines()[-1], f"error: planar: {code}", args)
        document = json.loads(result.stdout)
        self.assertEqual((document["version"], document["error"]), (1, code), args)
        return document

    def git(self, repo, *args):
        return subprocess.check_output([*GIT, "-C", repo, *map(str, args)], text=True, env=self.env).strip()

    def repo(self, name, commit=True):
        path = self.root / name
        path.mkdir(parents=True)
        self.git(path, "init", "-q")
        if commit:
            self.git(path, "commit", "-q", "--allow-empty", "-m", "first " + name)
        return path

    def tell(self, project, *repos, name=None):
        args = ["project", "tell", project, "--folder", self.root / "projects" / project]
        for repo in repos:
            args += ["--repo", repo]
        if name is not None:
            args += ["--name", name]
        return self.ask(*args)["project"]

    def which(self, directory):
        project = self.ask("which", directory)["project"]
        return project and project["id"]

    def paths(self, project):
        return {r["name"]: r["path"] for r in self.ask("project", "show", project)["project"]["repositories"]}


class HomeTest(Case):
    def test_a_read_without_a_home_creates_nothing(self):
        self.assertEqual(self.ask("which"),
                         {"version": 1, "directory": str(self.root), "project": None, "repository": None,
                          "moved_from": None})
        self.assertEqual(self.ask("project", "list"), {"version": 1, "registry": None, "projects": []})
        self.assertEqual(self.ask("workspace", "list"), {"version": 1, "workspaces": []})
        for args in (("which",), ("project", "list"), ("workspace", "list")):
            result = self.planar(*args)
            self.assertEqual((result.returncode, result.stdout),
                             (0, "none\n" if args == ("which",) else "nothing registered\n"), args)
        self.refused("UnknownProject", "project", "show", "p")
        self.refused("UnknownProject", "project", "forget", "p")
        self.refused("UnknownProject", "project", "tell-links", "p")
        self.refused("UnknownWorkspace", "workspace", "remove", "w")
        self.assertEqual(self.ask("list"), {"work_items": []})
        for args in (("history",), ("facts",), ("repo", "list"), ("sync",), ("orient", "--offline")):
            self.assertEqual(self.planar(*args).returncode, 0, args)
        self.assertFalse(self.home.exists())

    def test_the_identity_and_an_export_create_the_home(self):
        for args in (("home",), ("export",)):
            shutil.rmtree(self.home, ignore_errors=True)
            self.assertEqual(self.planar(*args).returncode, 0, args)
            self.assertTrue((self.home / "ledger.db").is_file(), args)

    def test_the_home_and_its_ledger_are_private(self):
        self.assertEqual(self.planar("new", "Item", "--next", "n").returncode, 0)
        self.assertEqual(stat.S_IMODE(self.home.stat().st_mode), 0o700)
        self.assertEqual(stat.S_IMODE((self.home / "ledger.db").stat().st_mode), 0o600)
        self.assertEqual([i["title"] for i in self.ask("list", "--directory", self.home)["work_items"]], ["Item"])

    def test_unset_and_empty_mean_the_default_and_relative_is_refused(self):
        del self.env["PLANAR_HOME"]
        self.tell("p")
        self.assertTrue((self.root / "user/.planar/ledger.db").is_file())
        self.assertEqual(len(self.ask("project", "list", PLANAR_HOME="")["projects"]), 1)
        for env in ({"PLANAR_HOME": "home"}, {"HOME": ""}, {"HOME": "user"}):
            for args in (("list",), ("which",)):
                result = self.planar(*args, **env)
                self.assertEqual((result.returncode, result.stderr), (1, "error: planar: InvalidPlanarHome\n"), env)
        self.assertFalse((self.root / "home").exists())

    def test_a_named_ledger_is_used_and_the_home_left_alone(self):
        for args in (("--directory", "a"), ("--database", "b.db")):
            self.assertEqual(self.planar("new", "Item", "--next", "n", *args).returncode, 0)
        (self.root / "c").mkdir()
        self.assertEqual(self.planar("new", "Item", "--next", "n", PLANAR_LEDGER="c").returncode, 0)
        self.assertFalse(self.home.exists())

    def test_the_registry_takes_no_named_ledger(self):
        for args in (("--directory", "a"), ("--database", "a"), ("--ledger", "a"), ("--ledger=a",)):
            for command in (("which",), ("project", "list"), ("workspace", "add", "w")):
                self.refused("LedgerNotAllowed", *command, *args)
        # The variable names the ledger of the ledger commands only.
        self.ask("workspace", "add", "w", PLANAR_LEDGER=str(self.root / "a"))
        self.assertFalse((self.root / "a").exists())
        self.assertEqual(len(self.ask("workspace", "list")["workspaces"]), 1)


class TellTest(Case):
    def test_telling_is_idempotent_and_replaces_the_repositories(self):
        app, lib = self.repo("app"), self.repo("lib")
        first = self.tell("PRJ-1", f"app={app}", f"lib={lib}", name="Game")
        self.assertEqual(first, {
            "id": "PRJ-1", "name": "Game", "folder": str(self.root / "projects/PRJ-1"), "workspace": None,
            "repositories": [{"name": "app", "path": str(app), "present": True},
                             {"name": "lib", "path": str(lib), "present": True}],
            "requires": [], "required_by": []})
        self.assertEqual(self.tell("PRJ-1", f"app={app}", f"lib={lib}", name="Game"), first)
        listed = self.ask("project", "list")
        self.assertEqual((listed["version"], listed["projects"]), (1, [first]))
        self.assertRegex(listed["registry"], r"\A[0-9a-f]{32}\Z")
        # A name without a path keeps the path held; one left out is removed;
        # a name not told keeps.
        self.assertEqual(self.tell("PRJ-1", "lib", "unknown")["repositories"], first["repositories"][1:])
        self.assertEqual(self.tell("PRJ-1")["name"], "Game")
        self.assertEqual(self.paths("PRJ-1"), {})
        self.assertEqual(self.which(app), None)

    def test_a_path_where_nothing_is_replaces_none_that_exists(self):
        app = self.repo("app")
        self.tell("p", f"app={app}")
        self.assertEqual(self.tell("p", f"app={self.root}/old")["repositories"][0]["path"], str(app))
        # With nothing held, it is taken as told.
        later = self.tell("q", f"later={self.root}/later")["repositories"][0]
        self.assertEqual(later, {"name": "later", "path": str(self.root / "later"), "present": False})

    def test_a_path_inside_a_work_tree_names_the_work_tree(self):
        app = self.repo("app")
        (app / "src").mkdir()
        self.assertEqual(self.tell("p", f"app={app}/src")["repositories"][0]["path"], str(app))
        self.refused("InvalidRepository", "project", "tell", "q", "--folder", "f", "--repo", "=x")
        (self.root / "file").write_text("")
        self.refused("InvalidRepository", "project", "tell", "q", "--folder", "f", "--repo", "x=file")
        # An empty argument is a usage error, as everywhere.
        self.assertEqual(self.planar("project", "tell", "", "--folder", "f").returncode, 2)
        self.refused("InvalidProject", "project", "tell", "q", "--folder", "")

    def test_one_repository_belongs_to_one_project(self):
        app = self.repo("App")
        self.git(app, "worktree", "add", "-q", self.root / "tree", "-b", "topic")
        (self.root / "link").symlink_to(app)
        (app / "sub").mkdir()
        self.tell("p", f"app={app}", name="Held")
        spellings = [app, f"{app}/", f"{app}/sub/..", self.root / "link", self.root / "tree"]
        if (self.root / "app").exists():  # a case-insensitive disk
            spellings.append(self.root / "app")
        for spelling in spellings:
            document = self.refused("RepositoryHeld", "project", "tell", "q", "--folder", "f",
                                    "--repo", f"x={spelling}")
            self.assertEqual(document["held_by"], {"id": "p", "name": "Held"}, spelling)
            self.assertIn("path", document)
        text = self.planar("project", "tell", "q", "--folder", "f", "--repo", f"x={app}")
        self.assertEqual(text.stderr, f"error: planar: {app} is held by project p (Held)\n"
                                      "error: planar: RepositoryHeld\n")
        # The refusal changed nothing.
        self.assertEqual([p["id"] for p in self.ask("project", "list")["projects"]], ["p"])
        self.refused("DuplicateRepository", "project", "tell", "p", "--folder", "f",
                     "--repo", f"a={app}", "--repo", f"b={self.root}/link")
        self.ask("project", "add", "q", "--folder", "f")
        self.refused("RepositoryHeld", "project", "repo", "set", "q", "x", app)

    def test_the_project_folder_is_never_opened(self):
        folder = self.root / "projects/p"
        folder.mkdir(parents=True)
        (folder / "secret").write_text("kept")
        folder.chmod(0)
        self.addCleanup(folder.chmod, 0o700)
        self.tell("p")
        self.ask("project", "show", "p")
        self.ask("project", "forget", "p")
        folder.chmod(0o700)
        self.assertEqual((folder / "secret").read_text(), "kept")

    def test_a_person_adds_corrects_and_forgets(self):
        app = self.repo("app")
        self.assertEqual(self.ask("project", "add", "p", "--folder", "f")["project"]["name"], "")
        self.refused("ProjectExists", "project", "add", "p", "--folder", "f")
        updated = self.ask("project", "update", "p", "--folder", "g", "--name", "N")["project"]
        self.assertEqual((updated["folder"], updated["name"]), (str(self.root / "g"), "N"))
        self.assertEqual(self.planar("project", "update", "p").returncode, 2)
        self.refused("UnknownProject", "project", "update", "z", "--name", "N")
        self.ask("project", "repo", "set", "p", "app", app)
        self.assertEqual(self.ask("project", "repo", "set", "p", "app", "gone")["project"]["repositories"],
                         [{"name": "app", "path": str(self.root / "gone"), "present": False}])
        self.refused("UnknownRepository", "project", "repo", "forget", "p", "nope")
        self.assertEqual(self.ask("project", "repo", "forget", "p", "app")["project"]["repositories"], [])
        self.assertEqual(self.ask("project", "forget", "p"), {"version": 1, "forgotten": "p"})
        self.assertTrue(app.is_dir())

    def test_hostile_names_and_paths_are_escaped_in_text(self):
        app = self.repo("a\nb")
        self.tell("p\x1b[2J", f"r\r={app}", name="n\nFolder: /etc")
        for args in (("project", "list"), ("which", app), ("project", "show", "p\x1b[2J")):
            out = self.planar(*args).stdout
            self.assertNotIn("\x1b", out, args)
            self.assertNotIn("\r", out, args)
            self.assertNotIn("\nFolder: /etc", out, args)
            self.assertIn(r'"p\x1b[2J" ("n\nFolder: /etc")', out, args)
        self.assertEqual(self.ask("which", app)["project"]["id"], "p\x1b[2J")

    def test_programs_may_tell_and_ask_at_once(self):
        with ThreadPoolExecutor(8) as pool:
            results = list(pool.map(
                lambda n: (self.planar("project", "tell", f"p{n}", "--folder", "f"),
                           self.planar("which"), self.planar("project", "list")), range(16)))
        for result in (r for group in results for r in group):
            self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(self.ask("project", "list")["projects"]), 16)


class WhichTest(Case):
    def test_from_any_depth_a_worktree_and_the_innermost(self):
        app = self.repo("app")
        (app / "a/b").mkdir(parents=True)
        inner = self.repo("app/vendor/inner")
        (inner / "deep").mkdir()
        self.git(app, "worktree", "add", "-q", self.root / "outside", "-b", "one")
        self.git(app, "worktree", "add", "-q", app / ".trees/inside", "-b", "two")
        self.git(inner, "worktree", "add", "-q", app / ".trees/of-inner", "-b", "three")
        unregistered = self.repo("app/other")
        self.tell("outer", f"app={app}")
        self.tell("inner", f"inner={inner}", name="Inner")
        self.tell("inner", f"inner={inner}")
        for directory, project in ((app, "outer"), (app / "a/b", "outer"), (app / ".git", "outer"),
                                   (inner, "inner"), (inner / "deep", "inner"), (self.root / "outside", "outer"),
                                   (app / ".trees/inside", "outer"), (app / ".trees/of-inner", "inner"),
                                   (unregistered, "outer"), (self.root, None)):
            self.assertEqual(self.which(directory), project, directory)
        answer = self.ask("which", cwd=inner / "deep")
        self.assertEqual(answer, {
            "version": 1, "directory": str(inner / "deep"),
            "project": {"id": "inner", "name": "Inner", "folder": str(self.root / "projects/inner"),
                        "workspace": None},
            "repository": {"name": "inner", "path": str(inner)}, "moved_from": None})
        self.assertEqual(self.planar("which", inner).stdout,
                         f"inner (Inner)\n  Folder: {self.root}/projects/inner\n  Repository: inner {inner}\n")
        self.refused("FileNotFound", "which", "nowhere")
        (self.root / "file").write_text("")
        self.refused("NotDir", "which", "file")

    def test_a_directory_without_git_is_a_repository_by_its_path(self):
        (self.root / "plain/sub").mkdir(parents=True)
        self.tell("p", "plain=plain")
        self.assertEqual(self.which(self.root / "plain/sub"), "p")


class MovedTest(Case):
    def test_a_moved_repository_is_corrected_when_asked_about(self):
        app = self.repo("app")
        self.git(app, "worktree", "add", "-q", app / ".trees/t", "-b", "t")
        self.tell("p", f"app={app}")
        moved = app.rename(self.root / "elsewhere")
        (moved / "sub").mkdir()
        answer = self.ask("which", moved / "sub")
        self.assertEqual((answer["project"]["id"], answer["repository"], answer["moved_from"]),
                         ("p", {"name": "app", "path": str(moved)}, str(app)))
        self.assertIsNone(self.ask("which", moved)["moved_from"])
        self.assertEqual(self.paths("p"), {"app": str(moved)})

    def test_a_new_clone_of_a_removed_repository_is_it_by_origin_and_commit(self):
        origin = self.repo("origin")
        self.git(self.root, "clone", "-q", origin, self.root / "first")
        self.tell("p", "app=first")
        self.git(self.root, "clone", "-q", origin, self.root / "second")
        # While the recorded path exists, a second clone is not a move.
        self.assertIsNone(self.which(self.root / "second"))
        self.assertEqual(self.paths("p"), {"app": str(self.root / "first")})
        shutil.rmtree(self.root / "first")
        self.assertEqual(self.which(self.root / "second"), "p")
        self.assertEqual(self.paths("p"), {"app": str(self.root / "second")})

    def test_a_name_or_a_shared_history_is_not_enough(self):
        app = self.repo("app")
        self.git(self.root, "clone", "-q", app, self.root / "fork")
        self.git(self.root / "fork", "remote", "set-url", "origin", "https://example.invalid/fork")
        self.tell("p", f"app={app}")
        shutil.rmtree(app)
        for directory in (self.repo("again/app"), self.root / "fork"):
            self.assertIsNone(self.which(directory), directory)
        self.assertEqual(self.paths("p"), {"app": str(app)})

    def test_another_repository_in_its_place_leaves_the_evidence(self):
        app = self.repo("app")
        self.tell("p", f"app={app}")
        moved = app.rename(self.root / "elsewhere")
        other = self.repo("app", commit=False)
        self.git(other, "commit", "-q", "--allow-empty", "-m", "another history")
        self.assertEqual(self.which(other), "p")
        shutil.rmtree(other)
        self.assertEqual(self.which(moved), "p")
        self.assertEqual(self.paths("p"), {"app": str(moved)})

    def test_two_that_match_correct_neither(self):
        origin = self.repo("origin")
        for name, project in (("one", "p"), ("two", "q")):
            self.git(self.root, "clone", "-q", origin, self.root / name)
            self.tell(project, f"app={name}")
        self.git(self.root, "clone", "-q", origin, self.root / "new")
        shutil.rmtree(self.root / "one")
        shutil.rmtree(self.root / "two")
        self.assertIsNone(self.which(self.root / "new"))
        self.ask("project", "repo", "set", "q", "app", self.root / "new")
        self.assertEqual(self.which(self.root / "new"), "q")

    def test_a_second_machine_is_told_its_paths_and_the_folder_is_untouched(self):
        folder = self.repo("projects/p")
        app, copy = self.repo("app"), self.root / "machine2"
        self.tell("p", f"app={app}")
        before = self.git(folder, "rev-parse", "HEAD"), sorted(os.listdir(folder))
        shutil.copytree(app, copy)
        second = self.root / "home2"
        self.ask("project", "tell", "p", "--folder", folder, "--repo", f"app={copy}", PLANAR_HOME=str(second))
        self.assertEqual(self.ask("which", copy, PLANAR_HOME=str(second))["project"]["id"], "p")
        self.assertEqual((self.git(folder, "rev-parse", "HEAD"), sorted(os.listdir(folder))), before)
        self.assertNotEqual(self.ask("project", "list")["registry"],
                            self.ask("project", "list", PLANAR_HOME=str(second))["registry"])


class LinkTest(Case):
    def test_links_are_replaced_and_shown_from_both_ends(self):
        self.tell("game", name="Game")
        self.tell("engine", name="Engine")
        told = self.ask("project", "tell-links", "game", "--requires", "engine=3",
                        "--requires", "a=b=unknown,broken")["project"]
        self.assertEqual(told["requires"], [
            {"project": "a=b", "name": None, "known": False, "versions_behind": None, "resolves": False},
            {"project": "engine", "name": "Engine", "known": True, "versions_behind": 3, "resolves": True}])
        engine = self.ask("project", "show", "engine")["project"]
        self.assertEqual(engine["required_by"],
                         [{"project": "game", "name": "Game", "versions_behind": 3, "resolves": True}])
        text = self.planar("project", "show", "game").stdout
        self.assertIn("  Requires: a=b (unknown here), unknown versions behind, broken\n", text)
        self.assertIn("  Requires: engine (Engine), 3 versions behind\n", text)
        for spec in ("engine", "=1", "engine=-1", "engine=x", "engine=1,ok", "game=1"):
            self.refused("InvalidLink", "project", "tell-links", "game", "--requires", spec)
        self.refused("InvalidLink", "project", "tell-links", "game", "--requires", "x=1", "--requires", "x=2")
        self.refused("UnknownProject", "project", "tell-links", "nobody", "--requires", "engine=1")
        self.assertEqual(len(self.ask("project", "show", "game")["project"]["requires"]), 2)
        self.assertEqual(self.ask("project", "tell-links", "game", "--requires", "engine=0")["project"]["requires"][0]
                         ["versions_behind"], 0)
        self.ask("project", "forget", "engine")
        self.assertFalse(self.ask("project", "show", "game")["project"]["requires"][0]["known"])
        self.assertEqual(self.ask("project", "tell-links", "game")["project"]["requires"], [])


class WorkspaceTest(Case):
    def test_a_project_is_in_at_most_one_workspace(self):
        self.tell("p", name="P")
        self.ask("workspace", "add", "games")
        self.ask("workspace", "add", "tools")
        self.refused("WorkspaceExists", "workspace", "add", "games")
        self.assertEqual(self.planar("workspace", "add", "").returncode, 2)
        self.refused("UnknownWorkspace", "workspace", "put", "nope", "p")
        self.refused("UnknownProject", "workspace", "put", "games", "nobody")
        self.ask("workspace", "put", "games", "p")
        member = {"id": "p", "name": "P"}
        self.assertEqual(self.ask("workspace", "put", "tools", "p"), {"version": 1, "workspaces": [
            {"name": "games", "projects": []}, {"name": "tools", "projects": [member]}]})
        self.refused("WorkspaceExists", "workspace", "rename", "tools", "games")
        self.ask("workspace", "rename", "tools", "kit")
        self.assertEqual(self.tell("p")["workspace"], "kit")
        self.assertEqual(self.planar("workspace", "list").stdout, "games\nkit\n  p (P)\n")
        self.ask("workspace", "take", "p")
        self.ask("workspace", "put", "kit", "p")
        self.ask("workspace", "remove", "kit")
        self.assertIsNone(self.ask("project", "show", "p")["project"]["workspace"])


class InFlightTest(Case):
    def test_items_of_the_home_ledger_that_name_a_repository(self):
        app, other = self.repo("app"), self.repo("other")
        self.git(app, "worktree", "add", "-q", self.root / "tree", "-b", "t")
        (self.root / "link").symlink_to(app)
        self.tell("p", f"app={app}")
        for title, repo in (("direct", app), ("spelled", self.root / "link"), ("tree", self.root / "tree"),
                            ("other", other), ("done", app)):
            self.assertEqual(self.planar("new", title, "--next", "n", "--repo", repo).returncode, 0)
        self.planar("update", "5", "--status", "done")
        # A ledger named by the caller is not the home's.
        self.planar("new", "elsewhere", "--next", "n", "--repo", app, "--directory", "named")
        items = self.ask("project", "show", "p")["items"]
        self.assertEqual([i["title"] for i in items], ["direct", "spelled", "tree"])
        self.assertEqual(items[0], {"id": 1, "status": "active", "title": "direct", "next_step": "n",
                                    "repositories": [str(app)]})
        self.assertIn("  In flight: #1 [active] direct\n    Next: n\n", self.planar("project", "show", "p").stdout)

    def test_a_path_registered_to_one_project_may_be_a_checkout_of_anothers_clone(self):
        app = self.repo("app")
        early, later = self.root / "early", self.repo("later")
        self.tell("p", f"app={app}")
        # Told before anything was there, and told of a clone that is then replaced.
        self.tell("q", f"early={early}")
        self.tell("r", f"later={later}")
        shutil.rmtree(later)
        for branch, tree in (("e", early), ("l", later)):
            self.git(app, "worktree", "add", "-q", tree, "-b", branch)
        for tree in (early, later):
            self.assertEqual(self.planar("new", tree.name, "--next", "n", "--repo", tree).returncode, 0)
        for project, titles in (("p", ["early", "later"]), ("q", ["early"]), ("r", ["later"])):
            self.assertEqual([i["title"] for i in self.ask("project", "show", project)["items"]], titles, project)
        self.assertIn("    Project: p, q\n", self.planar("map").stdout)


if __name__ == "__main__":
    unittest.main()
