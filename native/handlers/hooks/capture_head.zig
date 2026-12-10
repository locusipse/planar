//! The `capture-head` verb, run by the Git hooks: publish a receipt for the
//! repository's current commit into the ledger's pending directory. Opens no
//! ledger.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "capture-head",
    .desc = "Publish a commit receipt from Git",
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger capture-head" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const p = try session.paths(ctx.*, args.directory, args.database);
    try @import("../../capture.zig").publish(ctx.c, p.pending);
}

test "capture-head parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .capture_head);
    try std.testing.expectEqualStrings(".ledger", args.directory.?);
}
