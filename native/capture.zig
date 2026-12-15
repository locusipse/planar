//! Commit capture: the `Context` (allocator, I/O and child process helper)
//! that the native modules pass around, writing one receipt file per commit,
//! and draining receipts into the ledger. It never claims a commit for a work
//! item.
const std = @import("std");
const Db = @import("sqlite.zig").Db;
const Dir = std.Io.Dir;
pub const Context = struct {
    io: std.Io,
    a: std.mem.Allocator,
    pub fn child(c: Context, argv: []const []const u8) ![]const u8 {
        const result = try std.process.run(c.a, c.io, .{ .argv = argv });
        if (result.term != .exited or result.term.exited != 0) {
            try std.Io.File.stderr().writeStreamingAll(c.io, result.stderr);
            return error.ChildFailed;
        }
        return std.mem.trimEnd(u8, result.stdout, "\n");
    }
    /// Like `child`, for a question whose failure is an answer: prints nothing.
    pub fn probe(c: Context, argv: []const []const u8) ![]const u8 {
        const result = try std.process.run(c.a, c.io, .{ .argv = argv });
        if (result.term != .exited or result.term.exited != 0) return error.ChildFailed;
        return std.mem.trimEnd(u8, result.stdout, "\n");
    }
};
/// The clone a checkout belongs to: the directory holding Git's common
/// directory, which is the same for a clone and every worktree made from it.
/// A bare repository is its own clone.
pub fn cloneOf(c: Context, dir: []const u8) ![]const u8 {
    const common = try c.probe(&.{ "git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir" });
    return if (std.mem.eql(u8, std.fs.path.basename(common), ".git")) std.fs.path.dirname(common) orelse common else common;
}
pub fn publish(c: Context, path: []const u8) !void {
    const repo = try c.child(&.{ "git", "rev-parse", "--show-toplevel" });
    const clone = try cloneOf(c, ".");
    const hash = try c.child(&.{ "git", "rev-parse", "HEAD" });
    const branch = try c.child(&.{ "git", "branch", "--show-current" });
    const subject = try c.child(&.{ "git", "show", "-s", "--format=%s", hash });
    const clock = try Db.open(":memory:");
    defer clock.close();
    const stamp = try clock.scalar(c.a, "SELECT strftime('%FT%TZ','now')", &.{});
    const row = try std.json.Stringify.valueAlloc(c.a, .{ .repo = repo, .clone = clone, .commit_hash = hash, .branch = if (branch.len == 0) null else @as(?[]const u8, branch), .summary = subject, .time = stamp }, .{});
    var dir = try Dir.cwd().createDirPathOpen(c.io, path, .{});
    defer dir.close(c.io);
    var random: [16]u8 = undefined;
    try c.io.randomSecure(&random);
    // Share the Python publisher's sortable, 20-digit nanosecond prefix.
    const nanos: u96 = @intCast(std.Io.Clock.real.now(c.io).toNanoseconds());
    const name = try std.fmt.allocPrint(c.a, "{d:0>20}-{x}.json", .{ nanos, &random });
    var file = try dir.createFileAtomic(c.io, name, .{});
    defer file.deinit(c.io);
    try file.file.writeStreamingAll(c.io, row);
    try file.file.sync(c.io);
    try file.link(c.io);
}
const Receipt = struct { repo: []const u8, clone: ?[]const u8 = null, commit_hash: []const u8, branch: ?[]const u8, summary: []const u8, time: []const u8 };
pub fn drain(c: Context, db: Db, path: []const u8, writing: bool) !void {
    var dir = try Dir.cwd().createDirPathOpen(c.io, path, .{ .open_options = .{ .iterate = true } });
    defer dir.close(c.io);
    var names: std.ArrayList([]const u8) = .empty;
    var it = dir.iterate();
    while (try it.next(c.io)) |entry| {
        if (entry.kind == .file and std.mem.endsWith(u8, entry.name, ".json")) try names.append(c.a, try c.a.dupe(u8, entry.name));
    }
    std.mem.sort([]const u8, names.items, {}, struct {
        fn less(_: void, l: []const u8, r: []const u8) bool {
            return std.mem.lessThan(u8, l, r);
        }
    }.less);
    for (names.items) |name| {
        const bytes = dir.readFileAlloc(c.io, name, c.a, .unlimited) catch |err| switch (err) {
            error.FileNotFound => continue,
            else => return err,
        };
        _ = try std.json.parseFromSlice(Receipt, c.a, bytes, .{ .ignore_unknown_fields = true });
        _ = try db.scalar(c.a, "INSERT INTO captured_commits(repo,commit_hash,branch,summary,time) SELECT json_extract(?1,'$.repo'),json_extract(?1,'$.commit_hash'),json_extract(?1,'$.branch'),json_extract(?1,'$.summary'),json_extract(?1,'$.time') ON CONFLICT(repo,commit_hash) DO NOTHING", &.{bytes});
        // A receipt from before the clone was kept has none.
        _ = try db.scalar(c.a, "INSERT INTO clones(path,clone) SELECT json_extract(?1,'$.repo'),json_extract(?1,'$.clone') WHERE json_extract(?1,'$.clone') IS NOT NULL ON CONFLICT(path) DO UPDATE SET clone=excluded.clone", &.{bytes});
    }
    try db.exec("INSERT INTO events(time,repo,branch,commit_hash,actor,summary) SELECT time,repo,branch,commit_hash,'unclaimed',summary FROM captured_commits AS n WHERE NOT EXISTS (SELECT 1 FROM events AS e WHERE e.commit_hash=n.commit_hash AND coalesce((SELECT clone FROM clones WHERE path=e.repo),e.repo)=coalesce((SELECT clone FROM clones WHERE path=n.repo),n.repo)) ORDER BY time,rowid ON CONFLICT(repo,commit_hash) DO NOTHING");
    // The queue is acknowledged only after the rows survive a process exit.
    try db.exec("COMMIT");
    for (names.items) |name| dir.deleteFile(c.io, name) catch |err| switch (err) {
        error.FileNotFound => {},
        else => return err,
    };
    try db.exec(if (writing) "BEGIN IMMEDIATE" else "BEGIN");
}
