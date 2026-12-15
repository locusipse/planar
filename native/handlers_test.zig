//! Run tests for the handler files: each parses a command line against the
//! real tree, runs it through `runCommand` on a temporary ledger with a
//! test context whose standard output is a buffer, and checks the output
//! and the ledger. One or more per domain of `handlers.zig`.
const std = @import("std");
const cli = @import("cli");
const main = @import("main.zig");
const Context = @import("context.zig").Context;
const session = @import("session.zig");

/// A temporary directory, an arena and a context writing into a buffer.
const Harness = struct {
    tmp: std.testing.TmpDir,
    arena: std.heap.ArenaAllocator,
    out: std.Io.Writer.Allocating,
    ctx: Context,
    root: []const u8,

    fn init(h: *Harness) !void {
        h.tmp = std.testing.tmpDir(.{});
        h.arena = .init(std.testing.allocator);
        const a = h.arena.allocator();
        h.out = .init(a);
        h.ctx = try Context.init(std.testing.io, a, &h.out.writer);
        h.root = try std.fs.path.join(a, &.{ ".zig-cache", "tmp", &h.tmp.sub_path });
    }

    fn deinit(h: *Harness) void {
        h.arena.deinit();
        h.tmp.cleanup();
    }

    /// A path inside the temporary directory.
    fn path(h: *Harness, name: []const u8) ![]const u8 {
        return std.fs.path.join(h.arena.allocator(), &.{ h.root, name });
    }

    /// Run `planar --directory <ledger> --json <words>` and return what it
    /// printed, without the trailing newline.
    fn run(h: *Harness, ledger: []const u8, words: []const []const u8) ![]const u8 {
        return h.runAs(ledger, &.{"--json"}, words);
    }

    /// Run `planar --directory <ledger> <words>` and return its text output.
    fn text(h: *Harness, ledger: []const u8, words: []const []const u8) ![]const u8 {
        return h.runAs(ledger, &.{}, words);
    }

    fn runAs(h: *Harness, ledger: []const u8, flags: []const []const u8, words: []const []const u8) ![]const u8 {
        const a = h.arena.allocator();
        const argv = try std.mem.concat(a, []const u8, &.{ &.{ "planar", "--directory", try h.path(ledger) }, flags, words });
        // SAFETY: parse fills detail before it returns an error.
        var detail: cli.Detail = undefined;
        const result = try cli.parse(main.root, argv, &detail);
        h.out.clearRetainingCapacity();
        try main.runCommand(&h.ctx, result.match);
        return a.dupe(u8, std.mem.trimEnd(u8, h.out.written(), "\n"));
    }

    /// Run a command and parse its JSON output.
    fn json(h: *Harness, ledger: []const u8, words: []const []const u8) !std.json.Value {
        return (try std.json.parseFromSlice(std.json.Value, h.arena.allocator(), try h.run(ledger, words), .{})).value;
    }
};

fn field(value: std.json.Value, name: []const u8) std.json.Value {
    return value.object.get(name).?;
}

test "work: new, update, link and event change the item" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    try std.testing.expectEqualStrings("1", try h.run("a", &.{ "new", "Ledger", "--next", "write", "--repo", "planar" }));
    _ = try h.run("a", &.{ "update", "1", "--status", "blocked", "--next", "wait" });
    _ = try h.run("a", &.{ "link", "1", "docs/adr/0013.md", "--kind", "adr" });
    _ = try h.run("a", &.{ "event", "Reviewed", "--item", "1", "--actor", "claude" });
    const history = try h.json("a", &.{ "history", "--item", "1" });
    const item = field(history, "work_items").array.items[0];
    try std.testing.expectEqualStrings("blocked", field(item, "status").string);
    try std.testing.expectEqualStrings("wait", field(item, "next_step").string);
    const recorded = for (field(history, "events").array.items) |event| {
        if (std.mem.eql(u8, field(event, "summary").string, "Reviewed")) break true;
    } else false;
    try std.testing.expect(recorded);
}

test "work: part-of and blocked-by show in dependencies" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    _ = try h.run("a", &.{ "new", "Parent", "--next", "n" });
    _ = try h.run("a", &.{ "new", "Child", "--next", "n" });
    _ = try h.run("a", &.{ "part-of", "2", "--parent", "1" });
    _ = try h.run("a", &.{ "blocked-by", "2", "1" });
    const deps = try h.run("a", &.{ "dependencies", "2" });
    try std.testing.expect(std.mem.indexOf(u8, deps, "\"target\":1") != null);
}

test "claims: claim, then renew with the returned generation" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    _ = try h.run("a", &.{ "new", "Item", "--next", "n" });
    const claimed = try h.json("a", &.{ "claim", "1", "--holder", "claude", "--seconds", "60" });
    try std.testing.expectEqual(1, field(claimed, "generation").integer);
    const generation = try std.fmt.allocPrint(h.arena.allocator(), "{d}", .{field(claimed, "generation").integer});
    const renewed = try h.json("a", &.{ "renew", "1", "--holder", "claude", "--generation", generation, "--seconds", "3600" });
    try std.testing.expectEqual(1, field(renewed, "generation").integer);
    try std.testing.expect(std.mem.order(u8, field(renewed, "expires").string, field(claimed, "expires").string) == .gt);
    try std.testing.expectError(error.InvalidLeaseDuration, h.run("a", &.{ "renew", "1", "--holder", "claude", "--generation", "1", "--seconds", "0" }));
    try std.testing.expectError(error.EmptyHolder, h.run("a", &.{ "release", "1", "--holder", " ", "--generation", "1" }));
    _ = try h.run("a", &.{ "complete", "1", "--holder", "claude", "--generation", generation });
    const done = field(try h.json("a", &.{ "list", "--all" }), "work_items").array.items[0];
    try std.testing.expectEqualStrings("done", field(done, "status").string);
}

test "commits: record-commit records an unclaimed event once" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    const repo = try h.path("a");
    for (0..2) |_| {
        _ = try h.run("a", &.{ "record-commit", "--repo", repo, "--commit", "571745d", "--subject", "Subject\nbody", "--branch", "main" });
    }
    const events = field(try h.json("a", &.{ "history", "--unattached" }), "events").array.items;
    try std.testing.expectEqual(1, events.len);
    try std.testing.expectEqualStrings("Subject", field(events[0], "summary").string);
    try std.testing.expectEqualStrings("unclaimed", field(events[0], "actor").string);
}

test "authority: transfer to another home, then accept there" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    _ = try h.run("a", &.{ "new", "Moving", "--next", "n" });
    const home = (try h.json("b", &.{"home"})).string;
    const packet = try h.path("packet.json");
    try std.testing.expectEqualStrings(packet, (try h.json("a", &.{ "transfer", "1", "--to", home, "--out", packet })).string);
    _ = try h.run("b", &.{ "accept", packet });
    const items = field(try h.json("b", &.{"list"}), "work_items").array.items;
    try std.testing.expectEqual(1, items.len);
    try std.testing.expectEqualStrings("Moving", field(items[0], "title").string);
    try std.testing.expectError(error.PacketInsideLedger, h.run("a", &.{ "transfer", "1", "--to", home, "--out", try h.path("a/packet.json") }));
}

test "ledger: export, import into a new ledger, and migrate down and up" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    _ = try h.run("a", &.{ "new", "Kept", "--next", "n" });
    const backup = try h.path("backup.json");
    try std.testing.expectEqualStrings(backup, (try h.json("a", &.{ "export", "--out", backup })).string);
    try std.testing.expectEqualStrings("null", try h.run("b", &.{ "import", backup }));
    const items = field(try h.json("b", &.{"list"}), "work_items").array.items;
    try std.testing.expectEqualStrings("Kept", field(items[0], "title").string);
    _ = try h.run("b", &.{ "migrate", "down" });
    _ = try h.run("b", &.{ "migrate", "up" });
    const orient = try h.json("b", &.{ "orient", "--offline", "--events", "1" });
    try std.testing.expect(orient == .object);
}

test "hooks: setup-hooks refuses a database not named ledger.db" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    const argv = &.{ "planar", "--database", try h.path("other.db"), "setup-hooks", "--repo", h.root };
    // SAFETY: parse fills detail before it returns an error.
    var detail: cli.Detail = undefined;
    const result = try cli.parse(main.root, argv, &detail);
    try std.testing.expectError(error.NonstandardHookDatabase, main.runCommand(&h.ctx, result.match));
}

test "output: list and history print text through the context's writer" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    _ = try h.run("a", &.{ "new", "Ledger", "--next", "write", "--repo", "planar" });
    const list = try h.text("a", &.{"list"});
    try std.testing.expect(std.mem.startsWith(u8, list, "#1 [active] Ledger\n  Updated "));
    try std.testing.expect(std.mem.endsWith(u8, list, "Next: write\n  Repository: planar"));
    _ = try h.run("a", &.{ "event", "Reviewed", "--item", "1", "--actor", "claude" });
    const history = try h.text("a", &.{ "history", "--item", "1" });
    try std.testing.expect(std.mem.indexOf(u8, history, "Events\n") != null);
    try std.testing.expect(std.mem.indexOf(u8, history, " claude #1 Reviewed") != null);
}

test "facts: set replaces a source's value, drift lists the disagreement, unset removes it" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    _ = try h.run("a", &.{ "fact", "set", "repo/x/visibility", "private", "--source", "settings.toml" });
    try std.testing.expectEqual(0, field(try h.json("a", &.{ "facts", "--drift" }), "facts").array.items.len);
    _ = try h.run("a", &.{ "fact", "set", "repo/x/visibility", "public", "--source", "github", "--observed" });
    const drifting = field(try h.json("a", &.{ "facts", "--drift" }), "facts").array.items;
    try std.testing.expectEqual(1, drifting.len);
    const sources = field(drifting[0], "sources").array.items;
    try std.testing.expectEqual(2, sources.len);
    try std.testing.expectEqualStrings("github", field(sources[0], "source").string);
    try std.testing.expect(field(sources[0], "observed").bool);
    try std.testing.expect(!field(sources[1], "observed").bool);
    const orient = try h.json("a", &.{ "orient", "--offline" });
    try std.testing.expectEqual(1, field(orient, "drift").array.items.len);
    const text = try h.text("a", &.{ "facts", "repo/x/visibility" });
    try std.testing.expect(std.mem.startsWith(u8, text, "repo/x/visibility (drift)\n  github (observed): public (set "));
    _ = try h.run("a", &.{ "fact", "set", "repo/x/visibility", "public", "--source", "settings.toml" });
    try std.testing.expectEqual(0, field(try h.json("a", &.{ "facts", "--drift" }), "facts").array.items.len);
    _ = try h.run("a", &.{ "fact", "unset", "repo/x/visibility", "--source", "github" });
    try std.testing.expectEqual(1, field(field(try h.json("a", &.{"facts"}), "facts").array.items[0], "sources").array.items.len);
    try std.testing.expectError(error.NoSuchFact, h.run("a", &.{ "fact", "unset", "repo/x/visibility", "--source", "github" }));
    try std.testing.expectError(error.EmptyFactName, h.run("a", &.{ "fact", "set", " ", "v", "--source", "s" }));
}

/// Run `git` in `dir` as a fixed author and committer and return what it printed.
fn git(h: *Harness, dir: []const u8, committer: []const u8, args: []const []const u8) ![]const u8 {
    const a = h.arena.allocator();
    const base: []const []const u8 = &.{ "env", try std.fmt.allocPrint(a, "GIT_COMMITTER_EMAIL={s}", .{committer}), "git", "-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false" };
    return h.ctx.c.child(try std.mem.concat(a, []const u8, &.{ base, args }));
}

test "scan: repo add takes the baseline, a new commit is recorded once, a GitHub merge commit is skipped and its web edit is not" {
    var h: Harness = undefined;
    try h.init();
    defer h.deinit();
    const ordinary = "test@example.invalid";
    try std.Io.Dir.cwd().createDirPath(std.testing.io, h.root);
    const repo = try session.canonical(h.ctx.c, try h.path("clone"));
    _ = try git(&h, h.root, ordinary, &.{ "init", "-q", "-b", "main", repo });
    _ = try git(&h, repo, ordinary, &.{ "commit", "-q", "--allow-empty", "-m", "first" });
    try std.testing.expectEqualStrings(repo, (try h.json("a", &.{ "repo", "add", repo })).string);
    // `repo add` took the baseline, so the first sync is an ordinary scan.
    const baseline = try h.json("a", &.{"sync"});
    try std.testing.expectEqual(0, field(baseline, "recorded").integer);
    try std.testing.expect(!field(field(baseline, "repositories").array.items[0], "baseline").bool);
    _ = try git(&h, repo, ordinary, &.{ "commit", "-q", "--allow-empty", "-m", "second" });
    const sha = try git(&h, repo, ordinary, &.{ "rev-parse", "HEAD" });
    // A commit with one parent and GitHub's committer (the web editor) is work.
    _ = try git(&h, repo, "noreply@github.com", &.{ "commit", "-q", "--allow-empty", "-m", "edited on GitHub" });
    // A merge commit with that committer is not.
    _ = try git(&h, repo, ordinary, &.{ "checkout", "-q", "-b", "topic" });
    _ = try git(&h, repo, ordinary, &.{ "commit", "-q", "--allow-empty", "-m", "topic work" });
    _ = try git(&h, repo, ordinary, &.{ "checkout", "-q", "main" });
    _ = try git(&h, repo, "noreply@github.com", &.{ "merge", "-q", "--no-ff", "-m", "merge on GitHub", "topic" });
    try std.testing.expectEqual(3, field(try h.json("a", &.{"sync"}), "recorded").integer);
    try std.testing.expectEqual(0, field(try h.json("a", &.{"sync"}), "recorded").integer);
    const events = field(try h.json("a", &.{ "history", "--unattached" }), "events").array.items;
    try std.testing.expectEqual(3, events.len);
    var summaries: [3][]const u8 = undefined;
    for (events, 0..) |event, i| summaries[i] = field(event, "summary").string;
    std.mem.sort([]const u8, &summaries, {}, struct {
        fn less(_: void, l: []const u8, r: []const u8) bool {
            return std.mem.lessThan(u8, l, r);
        }
    }.less);
    try std.testing.expectEqualStrings("edited on GitHub", summaries[0]);
    try std.testing.expectEqualStrings("second", summaries[1]);
    try std.testing.expectEqualStrings("topic work", summaries[2]);
    for (events) |event| {
        if (std.mem.eql(u8, field(event, "commit_hash").string, sha)) {
            try std.testing.expectEqualStrings("main", field(event, "branch").string);
            try std.testing.expectEqualStrings(repo, field(event, "repo").string);
        }
    }
}
