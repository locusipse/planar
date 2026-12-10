//! The `dependencies` verb: print what a work item is part of and waits on.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "dependencies",
    .desc = "Show what a work item is part of and waits on",
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The work item's ID" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger dependencies 4" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .dependencies, .{ .item = args.item });
    try output.workResult(ctx.*, args.json, result);
}

test "dependencies parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .dependencies);
    try std.testing.expectEqual(4, args.item);
}
