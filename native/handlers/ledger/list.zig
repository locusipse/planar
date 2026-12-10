//! The `list` verb: the work items still in play, or all with `--all`.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "list",
    .desc = "List work items that are not done",
    .flags = &.{
        .{ .long = "--all", .kind = .bool, .default = .{ .bool = false }, .desc = "Include done and transferred items" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger list --all" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const p = try session.paths(ctx.*, args.directory, args.database);
    const db = try session.open(ctx.*, p, false);
    defer db.close();
    try session.drain(ctx.*, db, p, false);
    const result = try @import("../../queries.zig").read(ctx.c, db, "list", args.all, null, false);
    try db.exec("COMMIT");
    const parsed = try std.json.parseFromSlice(std.json.Value, ctx.c.a, result, .{});
    try output.rows(ctx.*, args.json, parsed.value);
}

test "list parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .list);
    try std.testing.expect(args.all);
    try std.testing.expect(!args.json);
}
