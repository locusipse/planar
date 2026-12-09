//! Reads a workspace export, validates each table and column, and loads it
//! into the ledger for import and restore; also computes the payload digest
//! the Python client records. It never writes an export.
const std = @import("std");
const Db = @import("sqlite.zig").Db;
const Context = @import("capture.zig").Context;
const Value = std.json.Value;
const eq = std.mem.eql;

const Kind = enum { id, integer, text, timestamp, strings, optional_text, optional_id };
const Column = struct { []const u8, Kind };
const Table = struct { name: []const u8, columns: []const Column, required: bool = false };
const tables = [_]Table{
    .{ .name = "work_items", .required = true, .columns = &.{ .{ "id", .id }, .{ "title", .text }, .{ "status", .text }, .{ "repos", .strings }, .{ "prs", .strings }, .{ "next_step", .text }, .{ "created", .timestamp }, .{ "updated", .timestamp } } },
    .{ .name = "events", .required = true, .columns = &.{ .{ "id", .id }, .{ "time", .timestamp }, .{ "repo", .optional_text }, .{ "branch", .optional_text }, .{ "commit_hash", .optional_text }, .{ "actor", .text }, .{ "summary", .text }, .{ "work_item_id", .optional_id } } },
    .{ .name = "links", .required = true, .columns = &.{ .{ "id", .id }, .{ "work_item_id", .id }, .{ "kind", .text }, .{ "target", .text }, .{ "added", .timestamp } } },
    .{ .name = "claims", .columns = &.{ .{ "item", .id }, .{ "generation", .integer }, .{ "holder", .optional_text }, .{ "expires", .optional_text } } },
    .{ .name = "edges", .columns = &.{ .{ "item", .id }, .{ "home", .text }, .{ "target", .id } } },
    .{ .name = "parents", .columns = &.{ .{ "item", .id }, .{ "home", .text }, .{ "target", .id } } },
    .{ .name = "departures", .columns = &.{ .{ "item", .id }, .{ "destination", .text }, .{ "packet", .text } } },
    .{ .name = "arrivals", .columns = &.{ .{ "receipt", .text }, .{ "item", .id }, .{ "digest", .text } } },
};

fn check(c: Context, db: Db, v: Value, kind: Kind) !void {
    if (v == .null and (kind == .optional_id or kind == .optional_text)) return;
    switch (kind) {
        .id, .optional_id, .integer => if (v != .integer or (kind != .integer and v.integer < 1)) return error.InvalidSnapshotInteger,
        else => if (v != .string) return error.InvalidSnapshotString,
    }
    if (kind == .timestamp) {
        const stamp = try db.scalar(c.a, "SELECT strftime('%Y-%m-%dT%H:%M:%SZ', ?, '+0 seconds')", &.{v.string});
        if (stamp.len != 20 or !eq(u8, stamp, v.string) or eq(u8, stamp[0..4], "0000")) return error.InvalidSnapshotTimestamp;
    }
    if (kind == .strings) {
        const list = (try std.json.parseFromSlice(Value, c.a, v.string, .{})).value;
        if (list != .array) return error.InvalidSnapshotList;
        for (list.array.items) |entry| if (entry != .string) return error.InvalidSnapshotList;
    }
}

fn less(_: void, left: []const u8, right: []const u8) bool {
    return std.mem.lessThan(u8, left, right);
}

// Existing Python imports recorded SHA-256 over json.dumps(..., sort_keys=True).
// Keep its separators and ASCII escaping so either client can retry an import.
fn canonical(c: Context, out: *std.Io.Writer, value: Value) anyerror!void {
    switch (value) {
        .object => |obj| {
            try out.writeByte('{');
            const keys = try c.a.dupe([]const u8, obj.keys());
            std.mem.sort([]const u8, keys, {}, less);
            for (keys, 0..) |key, i| {
                if (i != 0) try out.writeAll(", ");
                try std.json.Stringify.encodeJsonString(key, .{ .escape_unicode = true }, out);
                try out.writeAll(": ");
                try canonical(c, out, obj.get(key).?);
            }
            try out.writeByte('}');
        },
        .array => |items| {
            try out.writeByte('[');
            for (items.items, 0..) |v, i| {
                if (i != 0) try out.writeAll(", ");
                try canonical(c, out, v);
            }
            try out.writeByte(']');
        },
        .string => |s| try std.json.Stringify.encodeJsonString(s, .{ .escape_unicode = true }, out),
        .integer => |n| try out.print("{d}", .{n}),
        .null => try out.writeAll("null"),
        else => return error.InvalidSnapshotValue,
    }
}

fn insertRows(c: Context, db: Db, table: Table, rows: Value) !void {
    var names: std.ArrayList([]const u8) = .empty;
    var fields: std.ArrayList([]const u8) = .empty;
    for (table.columns) |column| {
        try names.append(c.a, column[0]);
        try fields.append(c.a, try std.fmt.allocPrint(c.a, "json_extract(value,'$.{s}')", .{column[0]}));
    }
    const sql = try std.fmt.allocPrintSentinel(c.a, "INSERT INTO {s}({s}) SELECT {s} FROM json_each(?)", .{ table.name, try std.mem.join(c.a, ",", names.items), try std.mem.join(c.a, ",", fields.items) }, 0);
    _ = try db.scalar(c.a, sql, &.{try std.json.Stringify.valueAlloc(c.a, rows, .{})});
}

pub fn load(c: Context, db: Db, file: []const u8, restore: bool) !void {
    const bytes = try std.Io.Dir.cwd().readFileAlloc(c.io, file, c.a, .unlimited);
    const root = (try std.json.parseFromSlice(Value, c.a, bytes, .{})).value;
    if (root != .object) return error.InvalidSnapshot;
    const version = root.object.get("schema_version") orelse return error.InvalidSnapshot;
    if (version != .integer or version.integer != 1) return error.UnsupportedSnapshot;
    const home = root.object.get("home") orelse Value.null;
    if (home != .null and home != .string) return error.InvalidHome;
    const has_home = home == .string and home.string.len > 0;
    if (has_home and !restore) return error.HomeBackupRequiresRestore;
    var payload: Value = .{ .object = .empty };
    for (tables) |table| {
        const rows = root.object.get(table.name) orelse {
            if (table.required) return error.MissingSnapshotTable;
            continue;
        };
        if (rows != .array) return error.InvalidSnapshotTable;
        for (rows.array.items) |row| {
            if (row != .object or row.object.count() != table.columns.len) return error.InvalidSnapshotColumns;
            for (table.columns) |col| try check(c, db, row.object.get(col[0]) orelse return error.InvalidSnapshotColumns, col[1]);
        }
        try payload.object.put(c.a, table.name, rows);
    }
    const digest = try payloadDigest(c, payload, if (has_home) home else .null);
    const prior = try db.scalar(c.a, "SELECT value FROM settings WHERE key='workspace_import'", &.{});
    if (eq(u8, prior, digest)) return;
    const occupied = try db.scalar(c.a, "SELECT EXISTS(SELECT 1 FROM work_items UNION ALL SELECT 1 FROM events UNION ALL SELECT 1 FROM links)", &.{});
    if (prior.len != 0 or !eq(u8, occupied, "0")) return error.ImportRequiresEmptyLedger;
    if (has_home) _ = try db.scalar(c.a, "INSERT INTO settings VALUES('home',?)", &.{home.string});
    for (tables) |table| {
        if (payload.object.get(table.name)) |rows| try insertRows(c, db, table, rows);
    }
    _ = try db.scalar(c.a, "INSERT INTO settings VALUES('workspace_import',?)", &.{digest});
}

pub fn payloadDigest(c: Context, payload: Value, home: Value) ![]const u8 {
    var encoded: std.Io.Writer.Allocating = .init(c.a);
    if (home != .null) {
        try encoded.writer.writeByte('[');
        try canonical(c, &encoded.writer, home);
        try encoded.writer.writeAll(", ");
    }
    try canonical(c, &encoded.writer, payload);
    if (home != .null) try encoded.writer.writeByte(']');
    var hash: [32]u8 = undefined;
    std.crypto.hash.sha2.Sha256.hash(encoded.written(), &hash, .{});
    return std.fmt.allocPrint(c.a, "{x}", .{&hash});
}
