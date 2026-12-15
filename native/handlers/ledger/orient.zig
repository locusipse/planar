//! The `orient` verb: scan the tracked repositories for new commits, then
//! show local work, problems, recent history and drifting facts, with the
//! state of open pull requests unless `--offline`. The scan reads only local
//! Git; `--offline` leaves out only the GitHub questions, and `--no-scan`
//! skips the scan for a caller that has just run `sync`.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const observe = @import("../../observe.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "orient",
    .desc = "Show local work, problems and recent history",
    .flags = &.{
        .{ .long = "--offline", .kind = .bool, .default = .{ .bool = false }, .desc = "Do not ask GitHub for the state of pull requests" },
        .{ .long = "--no-scan", .kind = .bool, .default = .{ .bool = false }, .desc = "Do not scan the tracked repositories; for a caller that has just run sync" },
        .{ .long = "--events", .kind = .int, .default = .{ .int = 10 }, .value_name = "N", .validator = eventCount, .desc = "How many recent events to show" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger orient --offline --events 5" },
    } },
};

fn eventCount(text: []const u8) ?[]const u8 {
    _ = std.fmt.parseInt(u32, text, 10) catch return "expected a whole number from 0 to 4294967295";
    return null;
}

pub fn run(ctx: *Context, args: anytype) !void {
    const p = try session.paths(ctx.*, args.directory, args.database);
    const db = try session.open(ctx.*, p, false);
    defer db.close();
    try session.drain(ctx.*, db, p, true);
    const scanned = if (args.no_scan) &.{} else try observe.scan(ctx.c, db, null);
    const drift = try observe.facts(ctx.c, db, null, true);
    const events = try std.fmt.allocPrint(ctx.c.a, "{d}", .{args.events});
    const result = try db.scalar(ctx.c.a, @embedFile("../../rows.sql") ++ @embedFile("../../orient.sql"), &.{ p.file, events });
    try db.exec("COMMIT");
    var parsed = try std.json.parseFromSlice(std.json.Value, ctx.c.a, result, .{});
    if (!args.offline) try @import("../../view.zig").checkPrs(ctx.c, &parsed.value);
    try @import("../../view.zig").scanProblems(ctx.c, &parsed.value, scanned);
    try parsed.value.object.put(ctx.c.a, "drift", (try std.json.parseFromSlice(std.json.Value, ctx.c.a, drift, .{})).value);
    try output.rows(ctx.*, args.json, parsed.value);
}

test "orient parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .orient);
    try std.testing.expect(args.offline);
    try std.testing.expectEqual(5, args.events);
    try std.testing.expectEqualStrings(".ledger", args.directory.?);
}
