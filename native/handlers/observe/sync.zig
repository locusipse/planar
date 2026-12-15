//! The `sync` verb: scan the tracked repositories, or one, and record the
//! commits not yet recorded. Reads only local Git.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const observe = @import("../../observe.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "sync",
    .desc = "Scan the tracked repositories and record their new commits",
    .flags = &.{
        .{ .long = "--repo", .kind = .path, .value_name = "PATH", .desc = "Scan only the clone of this repository" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger sync --repo ../planar" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const db = try session.openWriting(ctx.*, args.directory, args.database);
    defer db.close();
    const only: ?[]const u8 = if (args.repo) |path| try session.resolvePath(ctx.*, path) else null;
    const document = try observe.syncDocument(ctx.c, try observe.scan(ctx.c, db, only));
    try db.exec("COMMIT");
    const parsed = try std.json.parseFromSlice(std.json.Value, ctx.c.a, document, .{});
    try output.rows(ctx.*, args.json, parsed.value);
}

test "sync parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .sync);
    try std.testing.expectEqualStrings("../planar", args.repo.?);
}
