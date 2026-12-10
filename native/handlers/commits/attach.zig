//! The `attach` verb: attach a commit to a work item.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "attach",
    .desc = "Attach a commit to a work item",
    .flags = &([_]cli.Flag{
        .{ .long = "--repo", .kind = .path, .value_name = "PATH", .desc = "The commit's repository (default: the current one)" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The work item's ID" },
        .{ .name = "commit", .desc = "A commit reference" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger attach 3 HEAD --repo ../planar" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .attach, .{
        .item = args.item,
        .commit = args.commit,
        .repo = args.repo,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "attach parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .attach);
    try std.testing.expectEqual(3, args.item);
    try std.testing.expectEqualStrings("HEAD", args.commit);
}
