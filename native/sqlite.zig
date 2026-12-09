//! The extern declarations for the vendored SQLite C library and the `Db`
//! wrapper over them. It has no SQL of its own and no schema knowledge.
const std = @import("std");
const Handle = opaque {};
const Statement = opaque {};
extern fn sqlite3_open_v2([*:0]const u8, *?*Handle, c_int, ?[*:0]const u8) c_int;
extern fn sqlite3_close(*Handle) c_int;
extern fn sqlite3_busy_timeout(*Handle, c_int) c_int;
extern fn sqlite3_errmsg(*Handle) [*:0]const u8;
extern fn sqlite3_exec(*Handle, [*:0]const u8, ?*anyopaque, ?*anyopaque, ?*anyopaque) c_int;
extern fn sqlite3_prepare_v2(*Handle, [*:0]const u8, c_int, *?*Statement, ?*anyopaque) c_int;
extern fn sqlite3_finalize(*Statement) c_int;
extern fn sqlite3_step(*Statement) c_int;
extern fn sqlite3_bind_text(*Statement, c_int, [*]const u8, c_int, ?*anyopaque) c_int;
extern fn sqlite3_column_text(*Statement, c_int) ?[*:0]const u8;
extern fn sqlite3_column_bytes(*Statement, c_int) c_int;

pub const Db = struct {
    raw: *Handle,
    pub fn open(path: [:0]const u8) !Db {
        var handle: ?*Handle = null;
        const code = sqlite3_open_v2(path, &handle, 6, null);
        const db = Db{ .raw = handle orelse return error.OpenDatabase };
        errdefer db.close();
        try db.check(code);
        try db.check(sqlite3_busy_timeout(db.raw, 15000));
        return db;
    }
    pub fn close(db: Db) void {
        _ = sqlite3_close(db.raw);
    }
    fn check(db: Db, code: c_int) !void {
        if (code != 0) {
            std.log.err("planar: {s}", .{sqlite3_errmsg(db.raw)});
            return error.Database;
        }
    }
    pub fn exec(db: Db, sql: [:0]const u8) !void {
        try db.check(sqlite3_exec(db.raw, sql, null, null, null));
    }
    pub fn scalar(db: Db, a: std.mem.Allocator, sql: [:0]const u8, params: []const []const u8) ![]const u8 {
        var prepared: ?*Statement = null;
        try db.check(sqlite3_prepare_v2(db.raw, sql, -1, &prepared, null));
        const st = prepared orelse return error.EmptyQuery;
        defer _ = sqlite3_finalize(st);
        for (params, 1..) |v, i| try db.check(sqlite3_bind_text(st, @intCast(i), v.ptr, @intCast(v.len), null));
        switch (sqlite3_step(st)) {
            101 => return "",
            100 => {
                const ptr = sqlite3_column_text(st, 0) orelse return "";
                return a.dupe(u8, ptr[0..@intCast(sqlite3_column_bytes(st, 0))]);
            },
            else => |code| {
                try db.check(code);
                return error.Database;
            },
        }
    }
};
