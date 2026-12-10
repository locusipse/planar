//! The `transfer` verb: hand a work item to another home by writing a
//! packet for `accept` there. The packet may not go inside this ledger.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "transfer",
    .desc = "Write a packet that hands a work item to another home",
    .flags = &([_]cli.Flag{
        .{ .long = "--to", .kind = .string, .required = true, .value_name = "HOME", .desc = "The receiving home" },
        .{ .long = "--out", .kind = .path, .required = true, .value_name = "FILE", .desc = "Where to write the packet, outside this ledger" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The work item's ID" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger transfer 3 --to 7f3c --out packet.json" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .transfer, .{
        .item = args.item,
        .to = args.to,
        .out = args.out,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "transfer parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .transfer);
    try std.testing.expectEqual(3, args.item);
    try std.testing.expectEqualStrings("7f3c", args.to);
    try std.testing.expectEqualStrings("packet.json", args.out);
}
