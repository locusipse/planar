//! The `link` verb: attach an ADR, document, inbox item, pull request or
//! other target to a work item.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");
const claim_flags = handlers.claim_flags;

pub const cmd: cli.Cmd = .{
    .name = "link",
    .desc = "Link a document, pull request or other target to a work item",
    .flags = &([_]cli.Flag{
        .{ .long = "--kind", .kind = .choice, .choices = &.{ "adr", "doc", "inbox", "pr", "other" }, .default = .{ .choice = "other" }, .desc = "What the target is" },
    } ++ claim_flags),
    .positionals = &.{
        .{ .name = "item", .kind = .int, .desc = "The work item's ID" },
        .{ .name = "target", .desc = "A URL or path" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger link 3 docs/adr/0013.md --kind adr" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const result = try session.runWork(ctx.*, args.directory, args.database, .link, .{
        .item = args.item,
        .target = args.target,
        .kind = args.kind,
        .holder = args.holder,
        .generation = args.generation,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "link parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .link);
    try std.testing.expectEqual(3, args.item);
    try std.testing.expectEqualStrings("docs/adr/0013.md", args.target);
    try std.testing.expectEqualStrings("adr", args.kind);
}
