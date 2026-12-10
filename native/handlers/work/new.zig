//! The `new` verb: create a work item with its next step.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "new",
    .desc = "Create a work item",
    .flags = &.{
        .{ .long = "--next", .kind = .string, .required = true, .value_name = "STEP", .desc = "The next step" },
        .{ .long = "--status", .kind = .choice, .choices = handlers.statuses, .desc = "Its status (default active)" },
        .{ .long = "--repo", .kind = .path, .list = true, .value_name = "PATH", .desc = "A repository it touches; repeat for more" },
        .{ .long = "--pr", .kind = .string, .list = true, .value_name = "URL", .desc = "A pull request; repeat for more" },
    },
    .positionals = &.{
        .{ .name = "title", .desc = "The work item's title" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger new Ledger --next write --repo planar --repo products" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .new, .{
        .title = args.title,
        .next = args.next,
        .status = args.status,
        .repos = args.repo,
        .prs = args.pr,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "new parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .new);
    try std.testing.expectEqualStrings("Ledger", args.title);
    try std.testing.expectEqualStrings("write", args.next);
    try std.testing.expectEqual(2, args.repo.len);
    try std.testing.expectEqual(null, args.status);
}
