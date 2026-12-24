"""The work, claim, query, snapshot, transfer and upgrade commands, run on the
executable."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile
import unittest

from support import BINARY, ROOT, expect


class LedgerTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.directory = self.root / "ledger's home"

    def cli(self, *args, check=True, cwd=None):
        return subprocess.run([BINARY, "--directory", self.directory, *args],
                              cwd=cwd, check=check, capture_output=True, text=True)

    def sql(self, *statements):
        with closing(sqlite3.connect(self.directory / "ledger.db")) as db:
            for statement in statements:
                db.execute(statement)
            db.commit()

    def test_orientation_and_text(self):
        self.cli("new", "Prepare café", "--next", "Review", "--repo", "/tmp/a")
        self.cli("new", "Next", "--next", "Build")
        self.cli("link", "1", "docs/spec.md", "--kind", "doc")
        self.cli("claim", "2", "--holder", "worker")
        self.cli("blocked-by", "1", "2")
        self.cli("part-of", "1", "--parent", "2")
        # orient lists the latest update first. One time for both, so that a
        # second ending between the commands does not change the order.
        self.sql("UPDATE work_items SET updated = (SELECT max(updated) FROM work_items)")
        result = json.loads(self.cli("--json", "orient", "--offline").stdout)
        self.assertEqual([i["title"] for i in result["work_items"]], ["Prepare café", "Next"])
        expect(self, "orient.json", result, self.root)
        expect(self, "orient.txt", self.cli("orient", "--offline", "--events", "0").stdout, self.root)

    def test_commit_while_locked_and_replay(self):
        repo = self.root / "git repo"
        subprocess.run(["git", "init", "-q", repo], check=True)
        self.cli("orient", "--offline")
        self.cli("setup-hooks", "--repo", repo, "--dry-run")
        hook = repo / ".git/hooks/post-commit"
        self.assertFalse(hook.exists())
        self.cli("setup-hooks", "--repo", repo)
        self.cli("setup-hooks", "--repo", repo)
        with closing(sqlite3.connect(self.directory / "ledger.db")) as db:
            db.execute("BEGIN IMMEDIATE")
            subprocess.run(["git", "-C", repo, "-c", "user.name=Test", "-c",
                            "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
                            "commit", "--allow-empty", "-qm", "capture 'Ω'"], check=True, timeout=10)
            receipt, = (self.directory / "pending").glob("*.json")
            payload = receipt.read_bytes()
        with closing(sqlite3.connect(self.directory / "ledger.db")) as db:
            self.assertEqual(db.execute("SELECT COUNT(*) FROM events").fetchone()[0], 0)
        for _ in range(2):
            receipt.write_bytes(payload)
            result = json.loads(self.cli("--json", "orient", "--offline").stdout)
            self.assertFalse(receipt.exists())
            event, = result["unclaimed_commits"]
            self.assertEqual(event["summary"], "capture 'Ω'")
            self.assertEqual(event["repo"], str(repo.resolve()))
            self.assertEqual(result["events"], [event])
        hook.write_text("#!/bin/sh\nexit 8\n")
        self.assertNotEqual(self.cli("setup-hooks", "--repo", repo, check=False).returncode, 0)
        self.assertIn("exit 8", hook.read_text())

    def test_receipt_name_and_shape(self):
        repo = self.root / "repo"
        subprocess.run(["git", "init", "-q", "-b", "main", repo], check=True)
        subprocess.run(["git", "-C", repo, "-c", "user.name=Test", "-c",
                        "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
                        "commit", "--allow-empty", "-qm", "mixed publishers"], check=True)
        self.cli("capture-head", cwd=repo)
        receipt, = (self.directory / "pending").glob("*.json")
        self.assertRegex(receipt.name, r"^[0-9]{20}-")
        expect(self, "receipt.json", json.loads(receipt.read_text()), self.root)
        result = json.loads(self.cli("--json", "orient", "--offline").stdout)
        self.assertEqual([e["summary"] for e in result["events"]], ["mixed publishers"])
        self.assertFalse(receipt.exists())

    def test_queries_including_transferred_and_unattached(self):
        self.cli("new", "Straße", "--next", "Read")
        self.cli("new", "Closed", "--next", "Stop", "--status", "done")
        self.cli("new", "Move", "--next", "Send")
        self.cli("link", "1", "docs/100%_literal", "--kind", "doc")
        self.cli("event", "ΟΣ", "--item", "1")
        self.cli("event", "unattached record")
        self.cli("transfer", "3", "--to", "22222222-2222-4222-8222-222222222222",
                 "--out", self.root / "transfer.json")
        # Search reads times too, so "1" and "22" would match by the clock. This
        # time holds neither.
        then = "'2000-03-04T05:06:07Z'"
        self.sql(f"UPDATE work_items SET created = {then}, updated = {then}",
                 f"UPDATE events SET time = {then}", f"UPDATE links SET added = {then}",
                 # The transfer's random ID would decide whether "1" matches it.
                 "UPDATE events SET summary = substr(summary, 1, instr(summary, '(')) "
                 "|| '11111111-1111-4111-8111-111111111111)' WHERE summary LIKE 'Transferred%'")
        queries = [("list",), ("list", "--all"), ("history",), ("history", "--item", "3"),
                   ("history", "--unattached"),
                   *(("history", "--search", term) for term in
                     ("STRASSE", "ος", "100%_", "1", "work_item_id", "22", "missing"))]
        for number, args in enumerate(queries):
            with self.subTest(args=args):
                expect(self, f"query-{number:02}.txt", self.cli(*args).stdout, self.root)
                expect(self, f"query-{number:02}.json",
                       json.loads(self.cli("--json", *args).stdout), self.root)
        for args in (("history", "--item", "88"), ("history", "--item", "1", "--unattached")):
            self.assertNotEqual(self.cli(*args, check=False).returncode, 0)

    def test_export_and_restore(self):
        self.cli("new", "work", "--next", "review", "--repo", "a")
        self.cli("claim", "1", "--holder", "worker")
        self.cli("event", "an observation")
        dest = self.root / "copy.json"
        dest.write_text("previous")
        self.assertEqual(json.loads(self.cli("--json", "export", "--out", dest).stdout), str(dest))
        got = json.loads(dest.read_bytes())
        self.assertIn("exported", got)
        expect(self, "export.json", got, self.root)
        for suffix in ("", "-wal", "-shm", "-journal"):
            path = self.directory / ("ledger.db" + suffix)
            self.assertNotEqual(self.cli("export", "--out", path, check=False).returncode, 0)
        alias = self.root / "alias"
        alias.symlink_to(self.directory / "ledger.db")
        self.assertNotEqual(self.cli("export", "--out", alias, check=False).returncode, 0)
        self.assertTrue(alias.is_symlink())
        self.directory = self.root / "restored"
        self.cli("restore", dest, "--previous-home-offline")
        self.assertEqual(json.loads(self.cli("--json", "history").stdout)["work_items"][0]["claim"]["holder"], "worker")

    def test_work_lifecycle(self):
        def run(*args):
            return json.loads(self.cli("--json", *args).stdout)
        self.assertEqual(run("new", "first", "--next", "start", "--repo", "alpha",
                             "--repo", "alpha", "--pr", "https://example.org/1"), 1)
        self.assertEqual(run("home"), run("home"))
        lease = run("claim", "1", "--holder", "sam", "--seconds", "600")
        credentials = ("--holder", "sam", "--generation", str(lease["generation"]))
        self.assertNotEqual(self.cli("update", "1", "--title", "stolen", check=False).returncode, 0)
        self.assertNotEqual(self.cli("event", "stolen", "--item", "1", "--holder", "sam",
                                     "--generation", "2", check=False).returncode, 0)
        run("update", "1", "--title", "held", "--next", "", "--repo", "ß",
            "--repo", "alpha", "--pr", "https://example.org/2", *credentials)
        run("link", "1", "spec.md", "--kind", "doc", *credentials)
        run("link", "1", "spec.md", "--kind", "doc", *credentials)
        run("event", "observation", "--item", "1", "--actor", "sam", *credentials)
        run("renew", "1", "--seconds", "3600", *credentials)
        self.assertNotEqual(self.cli("update", "1", "--status", "done", *credentials,
                                     check=False).returncode, 0)
        run("release", "1", "--note", "next person", *credentials)
        lease = run("claim", "1", "--holder", "lee")
        self.assertEqual(lease["generation"], 2)
        self.assertNotEqual(self.cli("complete", "1", *credentials, check=False).returncode, 0)
        run("complete", "1", "--holder", "lee", "--generation", "2", "--note", "shipped")
        item, = run("list", "--all")["work_items"]
        self.assertEqual((item["status"], item["next_step"], item["title"]), ("done", "shipped", "held"))
        self.assertEqual(item["repos"], ["alpha", "ß"])
        self.assertEqual(len(item["links"]), 3)
        expect(self, "lifecycle.json", run("history"), self.root)

    def test_concurrent_and_departed_claims(self):
        self.cli("new", "bounded", "--next", "work")
        with ThreadPoolExecutor(4) as pool:
            results = list(pool.map(lambda i: self.cli("claim", "1", "--holder", str(i),
                                                       check=False), range(4)))
        self.assertEqual(sum(r.returncode == 0 for r in results), 1)
        self.cli("new", "send", "--next", "handoff")
        self.cli("transfer", "2", "--to", "22222222-2222-4222-8222-222222222222",
                 "--out", self.root / "packet")
        for args in (("claim", "2", "--holder", "old"), ("update", "2", "--next", "old"),
                     ("link", "2", "stale"), ("event", "stale", "--item", "2")):
            self.assertNotEqual(self.cli(*args, check=False).returncode, 0)

    def test_graph_cycles_and_external_references(self):
        for name in ("one", "two", "three"):
            self.cli("new", name, "--next", "work")
        def run(*args):
            return json.loads(self.cli("--json", *args).stdout)
        run("blocked-by", "3", "5", "--home", "elsewhere")
        run("blocked-by", "2", "3")
        result = run("blocked-by", "1", "2")
        self.assertEqual(result, [{"home": "", "target": 2}, {"home": "", "target": 3},
                                  {"home": "elsewhere", "target": 5}])
        self.assertEqual(result, run("dependencies", "1"))
        self.assertNotEqual(self.cli("blocked-by", "3", "1", check=False).returncode, 0)
        run("part-of", "2", "--parent", "1")
        run("part-of", "3", "--parent", "2")
        self.assertNotEqual(self.cli("part-of", "1", "--parent", "3", check=False).returncode, 0)
        run("part-of", "2", "--clear")
        self.assertNotIn("part_of", run("history", "--item", "2")["work_items"][0])
        for args in (("blocked-by", "1", "99"), ("part-of", "1", "--parent", "99")):
            refused = self.cli(*args, check=False)
            self.assertEqual((refused.returncode, refused.stderr), (1, "error: planar: UnknownTarget\n"), args)

    def test_orient_shows_ten_recent_events_by_default(self):
        for number in range(11):
            self.cli("event", f"event {number}")
        result = json.loads(self.cli("--json", "orient", "--offline").stdout)
        self.assertEqual(len(result["events"]), 10)

    def test_attribution_respects_prior_item_claim(self):
        repo = self.root / "repo"
        subprocess.run(["git", "init", "-q", repo], check=True)
        subprocess.run(["git", "-C", repo, "-c", "user.name=Test", "-c",
                        "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
                        "commit", "--allow-empty", "-qm", "receipt"], check=True)
        sha = subprocess.check_output(["git", "-C", repo, "rev-parse", "HEAD"], text=True).strip()
        self.cli("record-commit", "--repo", repo, "--commit", sha, "--subject", "first\nbody")
        self.cli("record-commit", "--repo", repo, "--commit", sha, "--subject", "duplicate")
        for name in ("first", "second"):
            self.cli("new", name, "--next", "work")
        self.assertEqual(self.cli("attribute", "1", "--repo", repo, "--actor", "worker",
                                  "--next", "review").stdout.strip(), sha)
        self.cli("claim", "1", "--holder", "guard")
        self.assertNotEqual(self.cli("attach", "2", sha, "--repo", repo, check=False).returncode, 0)
        self.cli("release", "1", "--holder", "guard", "--generation", "1")
        self.assertEqual(self.cli("attach", "2", sha[:9], "--repo", repo).stdout.strip(), sha)
        result = json.loads(self.cli("--json", "history", "--item", "2").stdout)
        event, = result["events"]
        self.assertEqual((event["actor"], event["summary"]), ("worker", "first"))
        self.assertEqual(result["work_items"][0]["repos"], [str(repo.resolve())])

    def test_a_worktree_commit_is_attributed_from_its_clone_and_after_removal(self):
        def git(*args, cwd):
            done = subprocess.run(["git", "-C", cwd, "-c", "user.name=Test", "-c",
                                   "user.email=test@example.invalid", "-c", "commit.gpgsign=false",
                                   *args], capture_output=True, text=True)
            self.assertEqual(done.returncode, 0, done.stderr)
        clone = (self.root / "clone").resolve()
        tree = self.root / "tree"
        subprocess.run(["git", "init", "-q", clone], check=True)
        git("commit", "--allow-empty", "-qm", "base", cwd=clone)
        git("worktree", "add", "-q", "-b", "feature", tree, cwd=clone)
        tree = tree.resolve()
        shas = []
        for subject in ("first", "second", "third"):
            git("commit", "--allow-empty", "-qm", subject, cwd=tree)
            shas.append(subprocess.check_output(["git", "-C", tree, "rev-parse", "HEAD"], text=True).strip())
            # Captured as the hook does: in the worktree, which names its clone.
            self.cli("capture-head", cwd=tree)
        for title in ("one", "two", "three", "four"):
            self.cli("new", title, "--next", "work")

        def history(item):
            return json.loads(self.cli("--json", "history", "--item", item).stdout)

        # From the clone: the latest unclaimed commit of any of its worktrees.
        self.assertEqual(self.cli("attribute", "1", "--actor", "claude",
                                  cwd=clone).stdout.strip(), shas[2])
        # The item names the clone, not the worktree.
        self.assertEqual(history("1")["work_items"][0]["repos"], [str(clone)])
        git("worktree", "remove", tree, cwd=clone)
        # After the worktree is gone: by its hash from the clone, and by
        # its removed path, which is kept as given.
        self.assertEqual(self.cli("attribute", "2", shas[1], "--actor", "codex",
                                  cwd=clone).stdout.strip(), shas[1])
        self.assertEqual(self.cli("attribute", "3", shas[0][:9], "--repo", tree, "--actor", "human",
                                  cwd=self.root).stdout.strip(), shas[0])
        event, = history("3")["events"]
        self.assertEqual((event["actor"], event["repo"]), ("human", str(tree)))
        self.assertEqual(history("3")["work_items"][0]["repos"], [str(clone)])
        # Two recorded commits with one hash, neither here: name the repository.
        self.cli("record-commit", "--repo", "/gone/a", "--commit", "a" * 40, "--subject", "a")
        self.cli("record-commit", "--repo", "/gone/b", "--commit", "a" * 40, "--subject", "b")
        self.assertNotEqual(self.cli("attach", "4", "a" * 40, cwd=self.root,
                                     check=False).returncode, 0)
        self.assertEqual(self.cli("attach", "4", "a" * 40, "--repo", "/gone/b",
                                  cwd=self.root).stdout.strip(), "a" * 40)
        self.assertEqual(history("4")["events"][0]["summary"], "b")
        # Too short to be a hash, and unknown to Git here.
        self.assertNotEqual(self.cli("attach", "4", "abc", cwd=self.root,
                                     check=False).returncode, 0)

    def table(self, path, name):
        with closing(sqlite3.connect(path)) as db:
            return db.execute("SELECT name FROM sqlite_schema WHERE name=?", (name,)).fetchone()

    def test_embedded_migrations_interoperate_and_refuse_drift(self):
        self.cli("new", "preserve", "--next", "resume")
        path = self.directory / "ledger.db"
        # Simulate the marked v2 database in use before there was a migration catalog.
        with closing(sqlite3.connect(path)) as db:
            db.execute("DROP TABLE _sqlx_migrations")
            db.commit()
        self.cli("migrate", "up")
        self.cli("migrate", "up")
        with closing(sqlite3.connect(path)) as db:
            rows = db.execute("SELECT version,typeof(checksum),length(checksum) "
                              "FROM _sqlx_migrations ORDER BY version").fetchall()
            self.assertEqual(rows, [(n, "blob", 48) for n in range(1, 7)])
        registry = ("project_links", "project_repositories", "projects", "workspaces", "registry")
        for dropped in (registry, ("facts",), ("repository_heads", "repositories"), ("clones",)):
            self.assertTrue(all(self.table(path, name) for name in dropped))
            self.cli("migrate", "down")
            self.assertFalse(any(self.table(path, name) for name in dropped))
        with closing(sqlite3.connect(path)) as db:
            self.assertTrue(db.execute("SELECT name FROM sqlite_schema WHERE name='claims'").fetchone())
        self.cli("migrate", "down")
        with closing(sqlite3.connect(path)) as db:
            self.assertFalse(db.execute("SELECT name FROM sqlite_schema WHERE name='claims'").fetchone())
            self.assertEqual(db.execute("SELECT title FROM work_items").fetchone(), ("preserve",))
        self.cli("list")
        with closing(sqlite3.connect(path)) as db:
            self.assertTrue(db.execute("SELECT name FROM sqlite_schema WHERE name='claims'").fetchone())
            db.execute("UPDATE _sqlx_migrations SET checksum=x'00' WHERE version=1")
            db.commit()
        self.assertNotEqual(self.cli("list", check=False).returncode, 0)
        self.assertNotEqual(self.cli("migrate", "down", check=False).returncode, 0)
        with closing(sqlite3.connect(path)) as db:
            self.assertEqual(db.execute("SELECT count(*) FROM _sqlx_migrations").fetchone(), (6,))

    def test_snapshot_retry_and_restore_authority(self):
        title = "Café 🧭\n\x7f"
        self.cli("new", title, "--next", "review", "--repo", "/tmp/project")
        self.cli("event", "ready", "--item", "1")
        self.cli("link", "1", "spec.md", "--kind", "doc")
        plain = self.root / "plain.json"
        self.cli("export", "--out", plain)
        source = self.directory
        self.directory = self.root / "copy"
        self.cli("import", plain)
        self.cli("update", "1", "--title", "edited")
        data = json.loads(plain.read_text())
        data["exported"] = "a later export"
        reordered = self.root / "reordered.json"
        reordered.write_text(json.dumps(data, sort_keys=True, ensure_ascii=False))
        self.cli("import", reordered)
        history = json.loads(self.cli("--json", "history").stdout)
        self.assertEqual(history["work_items"][0]["title"], "edited")
        self.assertEqual(history["events"][0]["summary"], "ready")
        self.directory = source
        self.cli("claim", "1", "--holder", "alice")
        self.cli("new", "parent", "--next", "work")
        self.cli("part-of", "2", "--parent", "1")
        self.cli("blocked-by", "2", "1")
        home = self.cli("home").stdout
        self.directory = self.root / "peer"
        peer = self.cli("home").stdout.strip()
        self.directory = source
        packet = self.root / "send.json"
        back = self.root / "return.json"
        self.cli("transfer", "2", "--to", peer, "--out", packet)
        self.directory = self.root / "peer"
        received = self.cli("accept", packet).stdout.strip()
        self.cli("transfer", received, "--to", home.strip(), "--out", back)
        self.directory = source
        returned = self.cli("accept", back).stdout
        backup = self.root / "home.json"
        self.cli("export", "--out", backup)
        self.directory = self.root / "restored"
        self.assertNotEqual(self.cli("import", backup, check=False).returncode, 0)
        self.assertNotEqual(self.cli("restore", backup, check=False).returncode, 0)
        self.cli("restore", backup, "--previous-home-offline")
        self.cli("restore", backup, "--previous-home-offline")
        self.assertEqual(self.cli("home").stdout, home)
        self.assertNotEqual(self.cli("claim", "1", "--holder", "bob", check=False).returncode, 0)
        copy = self.root / "restored.json"
        self.cli("export", "--out", copy)
        original, restored = (json.loads(p.read_text()) for p in (backup, copy))
        original.pop("exported")
        restored.pop("exported")
        self.assertTrue(original["arrivals"] and original["departures"])
        self.assertEqual(original, restored)
        self.assertEqual(self.cli("accept", back).stdout, returned)
        self.assertNotEqual(self.cli("update", "2", "--next", "stale", check=False).returncode, 0)

    def test_snapshot_validation_and_atomicity(self):
        self.cli("new", "one", "--next", "two")
        self.cli("event", "entry", "--item", "1")
        source = self.root / "source.json"
        self.cli("export", "--out", source)
        self.directory = self.root / "target"
        for table, field, value in (("events", "work_item_id", 99), ("events", "id", True),
                                    ("work_items", "repos", "[1]"), ("work_items", "extra", "x"),
                                    ("events", "time", "2026-02-30T00:00:00Z")):
            with self.subTest(field=field):
                bad = json.loads(source.read_text())
                bad[table][0][field] = value
                broken = self.root / "broken.json"
                broken.write_text(json.dumps(bad))
                self.assertNotEqual(self.cli("import", broken, check=False).returncode, 0)
                self.assertEqual(json.loads(self.cli("--json", "list").stdout)["work_items"], [])
        data = json.loads(source.read_text())
        data = {k: data[k] for k in ("schema_version", "events", "work_items", "links")}
        source.write_text(json.dumps(data))
        pending = self.directory / "pending" / "commit.json"
        pending.write_text(json.dumps(dict(repo="/tmp/r", branch="main", commit_hash="abc",
                                           summary="queued", time="2026-12-01T00:00:00Z")))
        self.assertIsNone(json.loads(self.cli("--json", "import", source).stdout))
        self.assertFalse(pending.exists())
        self.assertEqual(len(json.loads(self.cli("--json", "history").stdout)["events"]), 2)
        data["work_items"][0]["title"] = "conflict"
        source.write_text(json.dumps(data))
        self.assertNotEqual(self.cli("import", source, check=False).returncode, 0)

    def test_authority_transfer(self):
        root = self.root
        source, dest = root / "source", root / "destination"
        self.directory = dest
        destination = self.cli("home").stdout.strip()
        self.cli("event", "local attribution", "--repo", "repo", "--commit", "abc")
        self.directory = source
        origin = self.cli("home").stdout.strip()
        self.cli("new", "unrelated private work", "--next", "wait")
        self.cli("new", "café 🧭", "--next", "resume")
        self.cli("link", "2", "spec.md")
        self.cli("event", "source history", "--item", "2", "--repo", "repo", "--commit", "abc")
        self.cli("blocked-by", "2", "1")
        self.cli("part-of", "2", "--parent", "1")
        self.cli("claim", "2", "--holder", "agent")
        args = ["transfer", "2", "--to", destination, "--holder", "agent", "--generation"]
        packet = root / "packet.json"
        self.assertNotEqual(self.cli(*args, "2", "--out", packet, check=False).returncode, 0)
        self.assertNotEqual(self.cli(*args, "1", "--out", source / "inside", check=False).returncode, 0)
        self.assertNotEqual(self.cli(*args, "1", "--out", root / "missing/packet", check=False).returncode, 0)
        self.assertNotEqual(self.cli("update", "2", "--next", "stale", check=False).returncode, 0)
        self.cli(*args, "1", "--out", packet)
        payload = json.loads(packet.read_text())
        self.assertNotIn("unrelated private work", packet.read_text())
        expect(self, "packet.json", payload, self.root)
        self.cli(*args, "1", "--out", packet)
        self.assertEqual(payload, json.loads(packet.read_text()))
        self.assertNotEqual(self.cli("accept", packet, check=False).returncode, 0)
        self.directory = dest
        bad = root / "bad.json"
        broken = dict(payload, dependencies=[{"home": origin, "target": 0}])
        bad.write_text(json.dumps(broken))
        self.assertNotEqual(self.cli("accept", bad, check=False).returncode, 0)
        with ThreadPoolExecutor(max_workers=2) as pool:
            attempts = [pool.submit(self.cli, "accept", packet) for _ in range(2)]
            ident, replay = [attempt.result().stdout.strip() for attempt in attempts]
        self.assertEqual(ident, replay)
        self.assertEqual(ident, "1")
        self.assertEqual(self.cli("accept", packet).stdout.strip(), ident)
        changed = dict(payload, generation=9)
        bad.write_text(json.dumps(changed))
        self.assertNotEqual(self.cli("accept", bad, check=False).returncode, 0)
        view = json.loads(self.cli("--json", "history", "--item", ident).stdout)
        self.assertEqual(view["work_items"][0]["part_of"], {"home": origin, "target": 1})
        self.assertEqual(view["work_items"][0]["blocked_by"], [{"home": origin, "target": 1}])
        self.assertIn("source history [source commit abc]", [e["summary"] for e in view["events"]])
        lease = json.loads(self.cli("--json", "claim", ident, "--holder", "new").stdout)
        self.assertEqual(lease["generation"], 3)
        back = root / "back.json"
        self.cli("transfer", ident, "--to", origin, "--out", back, "--holder", "new",
                 "--generation", "3")
        self.directory = source
        self.assertEqual(self.cli("accept", back).stdout.strip(), "3")
        self.assertNotEqual(self.cli("claim", "2", "--holder", "old", check=False).returncode, 0)

    def test_original_workspace_v1_upgrade(self):
        schema = (ROOT / "internal/store/sql/workspace_v1.sql").read_text()
        for case in ("valid", "orphan", "custom", "bad-receipt"):
            with self.subTest(case=case):
                self.directory = self.root / case
                self.directory.mkdir()
                path = self.directory / "ledger.db"
                with closing(sqlite3.connect(path)) as db:
                    db.executescript(schema)
                    db.execute("PRAGMA user_version=1")
                    db.execute("INSERT INTO work_items VALUES(5,'legacy','active','[]','[]','resume','2026-12-01T00:00:00Z','2026-12-01T00:00:00Z')")
                    db.execute("INSERT INTO links VALUES(9,5,'doc','guide','2026-12-01T00:00:00Z')")
                    db.execute("INSERT INTO events VALUES(8,'2026-12-01T00:00:00Z','repo','main','abc','human','event',?)",
                               (99 if case == "orphan" else 5,))
                    if case == "custom":
                        db.execute("CREATE INDEX custom ON events(summary)")
                    db.commit()
                before = path.read_bytes()
                self.assertNotEqual(self.cli("migrate", "down", check=False).returncode, 0)
                self.assertEqual(path.read_bytes(), before)
                if case == "bad-receipt":
                    pending = self.directory / "pending"
                    pending.mkdir()
                    receipt = pending / "invalid.json"
                    receipt.write_text("{}")
                    self.assertNotEqual(self.cli("history", check=False).returncode, 0)
                    self.assertEqual(path.read_bytes(), before)
                    self.assertTrue(receipt.exists())
                    continue
                if case != "valid":
                    self.assertNotEqual(self.cli("migrate", "up", check=False).returncode, 0)
                    self.assertEqual(path.read_bytes(), before)
                    continue
                self.cli("migrate", "up")
                self.cli("migrate", "up")
                view = json.loads(self.cli("--json", "history").stdout)
                self.assertEqual(view["events"][0]["id"], 8)
                self.assertEqual(view["work_items"][0]["id"], 5)
                expect(self, "upgraded.json", view, self.root)
                with closing(sqlite3.connect(path)) as db:
                    self.assertEqual(db.execute("SELECT id, target FROM links").fetchall(), [(9, "guide")])
                    self.assertEqual(db.execute("PRAGMA user_version").fetchone(), (2,))
                    db.execute("INSERT INTO events(time,actor,summary) VALUES('2026-12-01T00:00:00Z','worker','next')")
                    self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(), [])

    def test_foreign_and_future_databases_untouched(self):
        self.directory.mkdir()
        path = self.directory / "ledger.db"
        for stmt in ("CREATE TABLE foreign_data(x)", "PRAGMA user_version=99"):
            with closing(sqlite3.connect(path)) as db:
                db.execute(stmt)
            before = path.read_bytes()
            self.assertNotEqual(self.cli("orient", "--offline", check=False).returncode, 0)
            self.assertEqual(path.read_bytes(), before)

    def test_malformed_receipt_survives(self):
        self.cli("orient", "--offline")
        path = self.directory / "pending/bad.json"
        path.write_text("{}")
        self.assertNotEqual(self.cli("orient", "--offline", check=False).returncode, 0)
        self.assertTrue(path.exists())

    def test_exit_codes(self):
        """Usage errors exit 2 and failures exit 1, exactly."""
        self.cli("new", "Item", "--next", "step")
        backup = self.root / "backup.json"
        usage = [
            ("list", "--bogus"),
            ("history", "--item", "1", "--unattached"),
            ("migrate", "sideways"),
            ("restore", backup),
            ("part-of", "1"),
            ("claim", "1"),
        ]
        runs = [self.cli(*args, check=False) for args in usage]
        runs.append(subprocess.run([BINARY, "--directory", self.directory, "--database", self.root / "other.db", "list"],
                                   capture_output=True, text=True))
        for result in runs:
            with self.subTest(args=result.args[1:]):
                self.assertEqual(result.returncode, 2)
                self.assertRegex(result.stderr, r"\Aerror: [^\n]*\n\Z")
        for args, name in ((("claim", "99", "--holder", "a"), "UnknownWorkItem"),
                           (("claim", "1", "--holder", "a", "--seconds", "0"), "InvalidLeaseDuration")):
            with self.subTest(args=args):
                result = self.cli(*args, check=False)
                self.assertEqual(result.returncode, 1)
                self.assertEqual(result.stderr, f"error: planar: {name}\n")

    def test_version_and_help(self):
        """Version and generated help."""
        version = subprocess.run([BINARY, "--version"], capture_output=True, text=True)
        self.assertEqual((version.returncode, version.stdout), (0, "planar 0.2.0\n"))
        root = subprocess.run([BINARY, "--help"], capture_output=True, text=True)
        self.assertEqual(root.returncode, 0)
        for name in ("orient", "claim", "transfer"):
            self.assertIn(name, root.stdout)
        claim = self.cli("claim", "--help")
        for flag in ("--holder", "--seconds"):
            self.assertIn(flag, claim.stdout)

    def test_search_folds_case_not_accents(self):
        """history --search folds case only, and its help says so."""
        help_text = self.cli("history", "--help").stdout
        search = next(line for line in help_text.splitlines() if "--search" in line)
        self.assertIn("ignoring case", search)
        self.assertNotIn("accent", search)
        self.cli("new", "Item", "--next", "n")
        self.cli("event", "migración del esquema", "--item", "1")

        def found(term):
            out = json.loads(self.cli("--json", "history", "--search", term).stdout)
            return [e["summary"] for e in out["events"]]
        self.assertIn("migración del esquema", found("MIGRACIÓN"))
        self.assertEqual(found("migracion"), [])

    def bare(self, *args, ledger=None):
        """Run the binary with no ledger flag, PLANAR_LEDGER set to `ledger` or unset,
        and its home in the test's folder."""
        env = {k: v for k, v in os.environ.items() if k != "PLANAR_LEDGER"}
        env.update(HOME=str(self.root), PLANAR_HOME=str(self.root / "home"))
        if ledger is not None:
            env["PLANAR_LEDGER"] = str(ledger)
        return subprocess.run([BINARY, *args], capture_output=True, text=True, env=env)

    def test_ledger_from_the_environment(self):
        """--ledger and PLANAR_LEDGER name a directory or a file; a flag wins."""
        self.cli("new", "Here", "--next", "n")
        database = self.directory / "ledger.db"
        for ledger in (self.directory, database):
            with self.subTest(ledger=ledger.name):
                result = self.bare("--json", "list", ledger=ledger)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual([i["title"] for i in json.loads(result.stdout)["work_items"]], ["Here"])
                flag = self.bare("--json", "list", "--ledger", str(ledger))
                self.assertEqual(flag.returncode, 0, flag.stderr)
                self.assertEqual([i["title"] for i in json.loads(flag.stdout)["work_items"]], ["Here"])
        other = self.root / "other"
        made = self.bare("new", "There", "--next", "n", "--directory", str(other), ledger=self.directory)
        self.assertEqual(made.returncode, 0, made.stderr)
        self.assertEqual([i["title"] for i in json.loads(self.cli("--json", "list").stdout)["work_items"]], ["Here"])
        self.assertTrue((other / "ledger.db").exists())
        both = self.bare("list", "--ledger", str(self.directory), "--directory", str(other))
        self.assertEqual(both.returncode, 2)

    def test_ledger_missing_or_not_found(self):
        """With no ledger named the home's is read; a --ledger path that does not exist
        is refused."""
        none = self.bare("--json", "list")
        self.assertEqual((none.returncode, none.stdout), (0, '{"work_items":[]}\n'))
        self.assertFalse((self.root / "home").exists())
        missing = self.bare("list", ledger=self.root / "nowhere")
        self.assertEqual((missing.returncode, missing.stderr), (1, "error: planar: LedgerNotFound\n"))
        self.assertFalse((self.root / "nowhere").exists())

    def test_ledger_variable_keeps_help(self):
        """With PLANAR_LEDGER set, bare planar prints help, and help names the variable."""
        bare = self.bare(ledger=self.directory)
        self.assertEqual(bare.returncode, 0, bare.stderr)
        self.assertIn("orient", bare.stdout)
        self.assertIn("PLANAR_LEDGER", self.bare("orient", "--help").stdout)

    def test_root_flags_after_the_verb(self):
        """Root flags are accepted after a work verb too."""
        self.cli("new", "One", "--next", "n")
        after = subprocess.run([BINARY, "new", "T", "--next", "n", "--directory", self.directory, "--json"],
                               capture_output=True, text=True, check=True)
        before = subprocess.run([BINARY, "--directory", self.directory, "--json", "new", "T2", "--next", "n"],
                                capture_output=True, text=True, check=True)
        ids = [json.loads(result.stdout) for result in (after, before)]
        self.assertTrue(all(isinstance(i, int) for i in ids))
        self.assertNotEqual(ids[0], ids[1])

    def test_bare_groups_print_help(self):
        """A bare group prints its help; with a flag left over it is an error."""
        bare = subprocess.run([BINARY], capture_output=True, text=True)
        self.assertEqual(bare.returncode, 0)
        self.assertIn("orient", bare.stdout)
        migrate = subprocess.run([BINARY, "migrate"], capture_output=True, text=True)
        self.assertEqual(migrate.returncode, 0)
        for name in ("up", "down"):
            self.assertIn(name, migrate.stdout)
        for args, where in (((), "planar"), (("migrate",), "migrate")):
            with self.subTest(args=args):
                result = self.cli(*args, check=False)
                self.assertEqual(result.returncode, 2)
                self.assertEqual(result.stderr, f"error: missing subcommand [in: {where}]\n")

    def test_empty_positionals(self):
        """An empty title or summary is a usage error and changes nothing."""
        self.cli("new", "Item", "--next", "step")
        before = self.cli("--json", "history").stdout
        for args in (("new", "", "--next", "x"), ("event", "")):
            with self.subTest(args=args):
                self.assertEqual(self.cli(*args, check=False).returncode, 2)
        self.assertEqual(self.cli("--json", "history").stdout, before)


if __name__ == "__main__":
    unittest.main()
