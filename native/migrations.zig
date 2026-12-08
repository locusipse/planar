const std = @import("std");
const catalog = @import("migration_catalog");
const Db = @import("sqlite.zig").Db;
const Context = @import("capture.zig").Context;

/// Caller holds a write transaction. Validate the entire applied prefix before
/// executing any SQL, including a requested single-step revert.
pub fn run(c: Context, db: Db, down: bool) !void {
    try db.exec(catalog.bootstrap);
    const count_text = try db.scalar(c.a, "SELECT count(*) FROM _sqlx_migrations", &.{});
    const count = try std.fmt.parseInt(usize, count_text, 10);
    if (count > catalog.scripts.len) return error.UnknownMigration;
    for (catalog.scripts[0..count]) |script| {
        const id = try std.fmt.allocPrint(c.a, "{d}", .{script.version});
        const saved = try db.scalar(c.a, "SELECT lower(hex(checksum)) FROM _sqlx_migrations WHERE version=? AND success=1", &.{id});
        if (!std.mem.eql(u8, saved, script.checksum)) return error.MigrationHistoryMismatch;
    }
    if (down) {
        if (count == 0) return error.NoAppliedMigration;
        try db.exec(catalog.scripts[count - 1].down);
        _ = try db.scalar(c.a, "DELETE FROM _sqlx_migrations WHERE version=?", &.{count_text});
        return;
    }
    for (catalog.scripts[count..]) |script| {
        const start = std.Io.Clock.awake.now(c.io);
        try db.exec(script.up);
        const elapsed = std.Io.Clock.awake.now(c.io).toNanoseconds() - start.toNanoseconds();
        _ = try db.scalar(c.a, "INSERT INTO _sqlx_migrations(version,description,success,checksum,execution_time) VALUES (?,?,1,unhex(?),?)", &.{ try std.fmt.allocPrint(c.a, "{d}", .{script.version}), script.description, script.checksum, try std.fmt.allocPrint(c.a, "{d}", .{elapsed}) });
    }
}
