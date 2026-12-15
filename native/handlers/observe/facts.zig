//! The `facts` verb: list the facts by key with every source, or only the
//! keys whose sources disagree.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const observe = @import("../../observe.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "facts",
    .desc = "List facts, each with what every source says of it",
    .flags = &.{
        .{ .long = "--drift", .kind = .bool, .default = .{ .bool = false }, .desc = "Only the keys whose sources do not all give the same value" },
    },
    .positionals = &.{
        .{ .name = "key", .required = false, .desc = "Only this key" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger facts --drift" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const db = try session.openWriting(ctx.*, args.directory, args.database);
    defer db.close();
    const found = try observe.facts(ctx.c, db, args.key, args.drift);
    try db.exec("COMMIT");
    const document = try std.fmt.allocPrint(ctx.c.a, "{{\"facts\":{s}}}", .{found});
    const parsed = try std.json.parseFromSlice(std.json.Value, ctx.c.a, document, .{});
    try output.rows(ctx.*, args.json, parsed.value);
}

test "facts parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .facts);
    try std.testing.expect(args.drift);
    try std.testing.expectEqual(null, args.key);
}
