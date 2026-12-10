//! The `home` verb: print this ledger's home identity, creating it on first
//! use.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "home",
    .desc = "Print this ledger's home identity",
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger home" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .home, .{});
    try output.workResult(ctx.*, args.json, result);
}

test "home parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .home);
    try std.testing.expectEqualStrings(".ledger", args.directory.?);
}
