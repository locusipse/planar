//! The `accept` verb: take authority over a work item from a transfer
//! packet written by another home.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "accept",
    .desc = "Accept a transfer packet",
    .positionals = &.{
        .{ .name = "file", .kind = .path, .desc = "The packet" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger accept packet.json" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .accept, .{ .target = args.file });
    try output.workResult(ctx.*, args.json, result);
}

test "accept parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .accept);
    try std.testing.expectEqualStrings("packet.json", args.file);
}
