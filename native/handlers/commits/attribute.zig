//! The `attribute` verb: name who made a commit, attach it to a work item and
//! set the item's next step.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "attribute",
    .desc = "Attribute a commit and attach it to a work item",
    .flags = &([_]cli.Flag{
        .{ .long = "--repo", .kind = .path, .value_name = "PATH", .desc = "The commit's repository (default: the current one)" },
        .{ .long = "--actor", .kind = .string, .required = true, .value_name = "NAME", .desc = "Who made the commit" },
        .{ .long = "--next", .kind = .string, .value_name = "STEP", .desc = "The work item's next step" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The work item's ID" },
        .{ .name = "commit", .required = false, .desc = "A commit reference (default: HEAD)" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger attribute 3 HEAD --actor claude --next review" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .attribute, .{
        .item = args.item,
        .commit = args.commit,
        .repo = args.repo,
        .actor = args.actor,
        .next = args.next,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "attribute parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .attribute);
    try std.testing.expectEqualStrings("HEAD", args.commit.?);
    try std.testing.expectEqualStrings("claude", args.actor);
    try std.testing.expectEqualStrings("review", args.next.?);
}
