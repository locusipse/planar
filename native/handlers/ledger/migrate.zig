//! The `migrate up` and `migrate down` verbs: apply the pending migrations,
//! or revert the latest one, and commit.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const handlers = @import("../../handlers.zig");

fn migrate(ctx: *Context, directory: ?[]const u8, database: ?[]const u8, revert: bool) !void {
    const p = try session.paths(ctx.*, directory, database);
    const db = try session.open(ctx.*, p, revert);
    defer db.close();
    try db.exec("COMMIT");
}

pub const up = struct {
    pub const cmd: cli.Cmd = .{
        .name = "up",
        .desc = "Apply every pending migration",
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger migrate up" }} },
    };
    pub fn run(ctx: *Context, args: anytype) !void {
        try migrate(ctx, args.directory, args.database, false);
    }
};

pub const down = struct {
    pub const cmd: cli.Cmd = .{
        .name = "down",
        .desc = "Revert the latest migration",
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger migrate down" }} },
    };
    pub fn run(ctx: *Context, args: anytype) !void {
        try migrate(ctx, args.directory, args.database, true);
    }
};

test "migrate parses its examples" {
    const a = try handlers.parseExample(up.cmd, 0, .migrate_up);
    try std.testing.expectEqualStrings(".ledger", a.directory.?);
    const b = try handlers.parseExample(down.cmd, 0, .migrate_down);
    try std.testing.expectEqualStrings(".ledger", b.directory.?);
}
