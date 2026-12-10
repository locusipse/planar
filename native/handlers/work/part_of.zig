//! The `part-of` verb: make a work item part of another, in this home or
//! another, or clear that.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "part-of",
    .desc = "Make a work item part of another, or clear it",
    .flags = &([_]cli.Flag{
        .{ .long = "--parent", .kind = .int, .value_name = "ID", .desc = "The parent work item" },
        .{ .long = "--clear", .kind = .bool, .default = .{ .bool = false }, .desc = "Remove the parent" },
        .{ .long = "--home", .kind = .string, .default = .{ .string = "" }, .value_name = "HOME", .desc = "The parent's home, when it is another ledger" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The work item's ID" },
    },
    .flag_groups = &.{
        .{ .name = "parent", .mode = .required_exactly_one, .flags = &.{ "--parent", "--clear" } },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger part-of 4 --parent 3" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .@"part-of", .{
        .item = args.item,
        .target_id = args.parent,
        .clear = args.clear,
        .external_home = args.home,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "part-of parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .part_of);
    try std.testing.expectEqual(4, args.item);
    try std.testing.expectEqual(3, args.parent.?);
    try std.testing.expect(!args.clear);
}
