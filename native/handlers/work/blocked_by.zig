//! The `blocked-by` verb: record that a work item waits on another, in this
//! home or another.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "blocked-by",
    .desc = "Record that a work item waits on another",
    .flags = &([_]cli.Flag{
        .{ .long = "--home", .kind = .string, .default = .{ .string = "" }, .value_name = "HOME", .desc = "The other item's home, when it is another ledger" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The waiting work item" },
        .{ .name = "target", .kind = .int, .desc = "The work item it waits on" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger blocked-by 4 3" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .@"blocked-by", .{
        .item = args.item,
        .target_id = args.target,
        .external_home = args.home,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "blocked-by parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .blocked_by);
    try std.testing.expectEqual(4, args.item);
    try std.testing.expectEqual(3, args.target);
}
