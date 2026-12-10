//! The `event` verb: record what happened, attached to a work item or to
//! none, and optionally to a commit.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "event",
    .desc = "Record an event",
    .flags = &([_]cli.Flag{
        .{ .long = "--item", .kind = .int, .value_name = "ID", .desc = "The work item it belongs to" },
        .{ .long = "--repo", .kind = .path, .value_name = "PATH", .desc = "The repository of the commit" },
        .{ .long = "--branch", .kind = .string, .value_name = "NAME", .desc = "The branch" },
        .{ .long = "--commit", .kind = .string, .value_name = "REF", .desc = "A commit to attach" },
        .{ .long = "--actor", .kind = .string, .default = .{ .string = "human" }, .value_name = "NAME", .desc = "Who did it" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "summary", .desc = "What happened" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger event Reviewed --item 3 --actor claude" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .event, .{
        .summary = args.summary,
        .item = args.item,
        .repo = args.repo,
        .branch = args.branch,
        .commit = args.commit,
        .actor = args.actor,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "event parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .event);
    try std.testing.expectEqualStrings("Reviewed", args.summary);
    try std.testing.expectEqual(3, args.item.?);
    try std.testing.expectEqualStrings("claude", args.actor);
}
