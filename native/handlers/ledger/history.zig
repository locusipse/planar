//! The `history` verb: work items and events, for one item, for events
//! attached to none, and filtered by a search term.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "history",
    .desc = "Show work items and their events",
    .flags = &.{
        .{ .long = "--item", .kind = .int, .value_name = "ID", .desc = "Only this work item and its events" },
        .{ .long = "--unattached", .kind = .bool, .default = .{ .bool = false }, .desc = "Only events attached to no work item" },
        .{ .long = "--search", .kind = .string, .value_name = "TEXT", .desc = "Only records that contain TEXT, ignoring case and accents" },
    },
    .flag_groups = &.{
        .{ .name = "scope", .mode = .mutually_exclusive, .flags = &.{ "--item", "--unattached" } },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger history --item 3 --search migration" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const a = ctx.c.a;
    const p = try session.paths(ctx.*, args.directory, args.database);
    const db = try session.open(ctx.*, p, false);
    defer db.close();
    try session.drain(ctx.*, db, p, false);
    const item = if (args.item) |id| try std.fmt.allocPrint(a, "{d}", .{id}) else null;
    const queries = @import("../../queries.zig");
    const result = try queries.read(ctx.c, db, "history", false, item, args.unattached);
    try db.exec("COMMIT");
    var parsed = try std.json.parseFromSlice(std.json.Value, a, result, .{});
    if (args.search) |term| try queries.filter(ctx.c, &parsed.value, term);
    try output.rows(ctx.*, args.json, parsed.value);
}

test "history parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .history);
    try std.testing.expectEqual(3, args.item.?);
    try std.testing.expectEqualStrings("migration", args.search.?);
    try std.testing.expect(!args.unattached);
}
