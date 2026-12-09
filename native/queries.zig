//! Read-side queries: the list and history JSON documents, the case-folded
//! text search over them, and writing exports and results to a file. It never
//! changes the ledger.
const std = @import("std");
const Context = @import("capture.zig").Context;
const Db = @import("sqlite.zig").Db;
const V = std.json.Value;
const rows = @embedFile("rows.sql");

pub fn read(c: Context, db: Db, cmd: []const u8, all: bool, item: ?[]const u8, unattached: bool) ![]const u8 {
    if (std.mem.eql(u8, cmd, "list")) return db.scalar(c.a, rows ++
        "SELECT json_object('work_items',json_group_array(json(doc) ORDER BY id)) FROM items WHERE ?1='all' OR (status!='done' AND json_extract(doc,'$.transferred_to') IS NULL)", &.{if (all) "all" else "active"});
    if (item) |id| {
        if ((try db.scalar(c.a, "SELECT id FROM work_items WHERE id=?1", &.{id})).len == 0) return error.UnknownWorkItem;
    }
    return db.scalar(c.a, rows ++
        "SELECT json_object('work_items',(SELECT json_group_array(json(doc) ORDER BY id) FROM items WHERE ?2!='unattached' AND (?1='' OR id=?1)), " ++
        "'events',(SELECT json_group_array(json(doc) ORDER BY time DESC,id DESC) FROM event_rows WHERE (?1='' OR work_item_id=?1) AND (?2!='unattached' OR work_item_id IS NULL)))", &.{ item orelse "", if (unattached) "unattached" else "" });
}

const Fold = struct {
    map: std.StringHashMap([]const u8),
    fn init(a: std.mem.Allocator) !Fold {
        var map = std.StringHashMap([]const u8).init(a);
        var lines = std.mem.tokenizeScalar(u8, @embedFile("casefold.tsv"), '\n');
        _ = lines.next();
        while (lines.next()) |line| {
            const sep = std.mem.indexOfScalar(u8, line, '\t').?;
            try map.put(line[0..sep], line[sep + 1 ..]);
        }
        return .{ .map = map };
    }
    fn apply(f: Fold, a: std.mem.Allocator, s: []const u8) ![]const u8 {
        var out: std.ArrayList(u8) = .empty;
        var it = (try std.unicode.Utf8View.init(s)).iterator();
        while (it.nextCodepointSlice()) |ch| try out.appendSlice(a, f.map.get(ch) orelse ch);
        return out.items;
    }
    fn matches(f: Fold, a: std.mem.Allocator, v: V, term: []const u8) anyerror!bool {
        switch (v) {
            .object => |obj| {
                for (obj.values()) |child| if (try f.matches(a, child, term)) return true;
            },
            .array => |arr| {
                for (arr.items) |child| if (try f.matches(a, child, term)) return true;
            },
            .string => |s| return std.mem.indexOf(u8, try f.apply(a, s), term) != null,
            .integer => |i| return std.mem.indexOf(u8, try std.fmt.allocPrint(a, "{d}", .{i}), term) != null,
            else => {},
        }
        return false;
    }
};
pub fn filter(c: Context, root: *V, search: []const u8) !void {
    if (search.len == 0) return;
    const fold = try Fold.init(c.a);
    const term = try fold.apply(c.a, search);
    var scratch = std.heap.ArenaAllocator.init(std.heap.page_allocator);
    defer scratch.deinit();
    for ([_][]const u8{ "work_items", "events" }) |key| {
        const arr = &root.object.getPtr(key).?.array;
        var n: usize = 0;
        for (arr.items) |v| {
            // Reuse temporary search buffers after each record.
            _ = scratch.reset(.retain_capacity);
            if (try fold.matches(scratch.allocator(), v, term)) {
                arr.items[n] = v;
                n += 1;
            }
        }
        arr.shrinkRetainingCapacity(n);
    }
}
pub fn writeExport(c: Context, db: Db, path: []const u8) !void {
    const result = try db.scalar(c.a, @embedFile("export.sql"), &.{});
    try db.exec("COMMIT");
    try writeJson(c, path, result);
}
pub fn writeJson(c: Context, path: []const u8, result: []const u8) !void {
    var file = try std.Io.Dir.cwd().createFileAtomic(c.io, path, .{ .replace = true });
    defer file.deinit(c.io);
    try file.file.writeStreamingAll(c.io, result);
    try file.file.writeStreamingAll(c.io, "\n");
    try file.file.sync(c.io);
    try file.replace(c.io);
}
