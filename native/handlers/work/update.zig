//! The `update` verb: change a work item's title, next step, status,
//! repositories or pull requests.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "update",
    .desc = "Change a work item",
    .flags = &([_]cli.Flag{
        .{ .long = "--title", .kind = .string, .value_name = "TITLE", .desc = "A new title" },
        .{ .long = "--next", .kind = .string, .value_name = "STEP", .desc = "A new next step" },
        .{ .long = "--status", .kind = .choice, .choices = handlers.statuses, .desc = "A new status; done with a claim needs complete" },
        .{ .long = "--repo", .kind = .path, .list = true, .value_name = "PATH", .desc = "Add a repository; repeat for more" },
        .{ .long = "--pr", .kind = .string, .list = true, .value_name = "URL", .desc = "Add a pull request; repeat for more" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The work item's ID" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger update 3 --status blocked --next wait" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .update, .{
        .item = args.item,
        .title = args.title,
        .next = args.next,
        .status = args.status,
        .repos = args.repo,
        .prs = args.pr,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "update parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .update);
    try std.testing.expectEqual(3, args.item);
    try std.testing.expectEqualStrings("blocked", args.status.?);
    try std.testing.expectEqualStrings("wait", args.next.?);
}
