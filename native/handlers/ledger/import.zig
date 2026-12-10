//! The `import` verb: load a workspace export into an empty ledger.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "import",
    .desc = "Load an export into an empty ledger",
    .positionals = &.{
        .{ .name = "file", .kind = .path, .desc = "The export to load" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger import backup.json" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    try load(ctx, args.directory, args.database, args.json, args.file, false);
}

/// Load a snapshot as `import` or `restore` does: open, load, drain, commit,
/// and print `null` with `--json`.
pub fn load(ctx: *Context, directory: ?[]const u8, database: ?[]const u8, json: bool, file: []const u8, restore: bool) !void {
    const p = try session.paths(ctx.*, directory, database);
    const db = try session.open(ctx.*, p, false);
    defer db.close();
    try @import("../../snapshot.zig").load(ctx.c, db, file, restore);
    try session.drain(ctx.*, db, p, false);
    try db.exec("COMMIT");
    if (json) try ctx.write("null\n");
}

test "import parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .import);
    try std.testing.expectEqualStrings("backup.json", args.file);
}
