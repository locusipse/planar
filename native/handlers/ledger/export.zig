//! The `export` verb: write the whole ledger as one JSON file, by default
//! `export-<time>.json` in the ledger's directory, and print its path.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "export",
    .desc = "Write the ledger to a JSON file and print its path",
    .flags = &.{
        .{ .long = "--out", .kind = .path, .value_name = "FILE", .desc = "Where to write it (default: export-<time>.json in the ledger's directory)" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger export --out backup.json" },
    } },
};

/// No `COMMIT`, as before: the read transaction ends when the database
/// closes.
pub fn run(ctx: *Context, args: anytype) !void {
    const a = ctx.c.a;
    const p = try session.paths(ctx.*, args.directory, args.database);
    const db = try session.open(ctx.*, p, false);
    defer db.close();
    try session.drain(ctx.*, db, p, false);
    const stamp = try db.scalar(a, "SELECT strftime('%Y-%m-%dT%H-%M-%SZ','now')", &.{});
    const dest = args.out orelse try std.fmt.allocPrint(a, "{s}/export-{s}.json", .{ p.dir, stamp });
    try session.checkExportPath(ctx.*, p, dest);
    try @import("../../queries.zig").writeExport(ctx.c, db, dest);
    try output.path(ctx.*, args.json, dest);
}

test "export parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .@"export");
    try std.testing.expectEqualStrings("backup.json", args.out.?);
}
