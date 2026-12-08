const std = @import("std");
const capture = @import("capture.zig");
const Db = @import("sqlite.zig").Db;
const work = @import("work.zig");
const Dir = std.Io.Dir;
const eq = std.mem.eql;
const usage =
    \\planar (--directory DIR | --database FILE) [--json] COMMAND
    \\  orient [--offline] [--events N]   local work, problems and recent history
    \\  list [--all] | history [--item ID | --unattached] [--search TEXT]
    \\  new | update | link | event | home | claim | renew | release | complete
    \\  dependencies | blocked-by | part-of | record-commit | attach | attribute
    \\  transfer ID --to HOME --out FILE [--holder NAME --generation N] | accept FILE
    \\  export [--out FILE] | migrate up | migrate down
    \\  import FILE | restore FILE --previous-home-offline
    \\  setup-hooks --repo PATH [--dry-run]
    \\  capture-head                      publish a commit receipt from Git
    \\
;
const Options = struct {
    work_cmd: ?work.Command = null,
    work_argv: []const [:0]const u8 = &.{},
    directory: ?[]const u8 = null,
    database: ?[]const u8 = null,
    command: []const u8 = "",
    json: bool = false,
    events: []const u8 = "10",
    repo: ?[]const u8 = null,
    all: bool = false,
    unattached: bool = false,
    item: ?[]const u8 = null,
    search: ?[]const u8 = null,
    destination: ?[]const u8 = null,
    snapshot: ?[]const u8 = null,
    migrate_down: bool = false,
    dry: bool = false,
    offline: bool = false,
    fn parse(argv: []const [:0]const u8) !Options {
        var o: Options = .{};
        var i: usize = 0;
        while (i < argv.len) : (i += 1) {
            const arg = argv[i];
            if (eq(u8, arg, "--json")) {
                o.json = true;
                continue;
            }
            if (eq(u8, arg, "--all") and eq(u8, o.command, "list")) {
                o.all = true;
                continue;
            }
            if (eq(u8, arg, "--unattached") and eq(u8, o.command, "history")) {
                o.unattached = true;
                continue;
            }
            if (eq(u8, o.command, "history") and (eq(u8, arg, "--item") or eq(u8, arg, "--search"))) {
                i += 1;
                if (i >= argv.len) return error.Usage;
                if (eq(u8, arg, "--search")) o.search = argv[i] else {
                    _ = std.fmt.parseInt(i64, argv[i], 10) catch return error.Usage;
                    o.item = argv[i];
                }
                continue;
            }
            if (eq(u8, arg, "--out") and eq(u8, o.command, "export")) {
                i += 1;
                if (i >= argv.len) return error.Usage;
                o.destination = argv[i];
                continue;
            }
            if (eq(u8, arg, "--offline") and eq(u8, o.command, "orient")) {
                o.offline = true;
                continue;
            }
            if (eq(u8, arg, "--dry-run") and eq(u8, o.command, "setup-hooks")) {
                o.dry = true;
                continue;
            }
            if (eq(u8, arg, "--directory") or eq(u8, arg, "--database") or eq(u8, arg, "--events") or eq(u8, arg, "--repo")) {
                i += 1;
                if (i >= argv.len) return error.Usage;
                const value = argv[i];
                if (eq(u8, arg, "--directory")) {
                    o.directory = value;
                } else if (eq(u8, arg, "--database")) {
                    o.database = value;
                } else if (eq(u8, arg, "--events") and eq(u8, o.command, "orient")) {
                    _ = std.fmt.parseInt(u32, value, 10) catch return error.Usage;
                    o.events = value;
                } else if (eq(u8, arg, "--repo") and eq(u8, o.command, "setup-hooks")) {
                    o.repo = value;
                } else return error.Usage;
                continue;
            }
            if (o.command.len == 0 and (eq(u8, arg, "import") or eq(u8, arg, "restore"))) {
                const restore = eq(u8, arg, "restore");
                const rest = argv[i + 1 ..];
                if (restore) {
                    if (rest.len != 2) return error.Usage;
                    const flag = "--previous-home-offline";
                    if (eq(u8, rest[1], flag)) {
                        o.snapshot = rest[0];
                    } else if (eq(u8, rest[0], flag)) {
                        o.snapshot = rest[1];
                    } else return error.Usage;
                } else {
                    if (rest.len != 1) return error.Usage;
                    o.snapshot = rest[0];
                }
                o.command = arg;
                break;
            }
            if (o.command.len == 0 and eq(u8, arg, "migrate")) {
                if (i + 2 != argv.len) return error.Usage;
                o.command = arg;
                o.migrate_down = eq(u8, argv[i + 1], "down");
                if (!o.migrate_down and !eq(u8, argv[i + 1], "up")) return error.Usage;
                break;
            }
            if (o.command.len == 0) {
                if (std.meta.stringToEnum(work.Command, arg)) |cmd| {
                    o.command = arg;
                    o.work_cmd = cmd;
                    o.work_argv = argv[i + 1 ..];
                    break;
                }
            }
            if (o.command.len > 0 or !(eq(u8, arg, "list") or eq(u8, arg, "history") or eq(u8, arg, "export") or eq(u8, arg, "orient") or eq(u8, arg, "setup-hooks") or eq(u8, arg, "capture-head"))) return error.Usage;
            o.command = arg;
        }
        if (o.item != null and o.unattached) return error.Usage;
        if ((o.directory == null) == (o.database == null) or o.command.len == 0 or (eq(u8, o.command, "setup-hooks") and o.repo == null)) return error.Usage;
        return o;
    }
};
fn openLedger(c: capture.Context, path: [:0]const u8, down: bool) !Db {
    const db = try Db.open(path);
    errdefer db.close();
    try db.exec("PRAGMA foreign_keys=ON; BEGIN IMMEDIATE");
    const ver = try db.scalar(c.a, "PRAGMA user_version", &.{});
    const marker = try db.scalar(c.a, "PRAGMA application_id", &.{});
    const migrations = @import("migrations.zig");
    const legacy = eq(u8, ver, "1") and eq(u8, marker, "0");
    if (legacy) {
        if (down) return error.NoAppliedMigration;
        try migrations.prepareLegacy(c, db);
    } else if (eq(u8, ver, "0") and eq(u8, marker, "0")) {
        const tables = try db.scalar(c.a, "SELECT count(*) FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'", &.{});
        if (!eq(u8, tables, "0")) return error.UnrecognizedLedger;
    } else if (!eq(u8, ver, "2") or !eq(u8, marker, "1347178066")) return error.UnsupportedLedger;
    try migrations.run(c, db, down);
    if (legacy) try migrations.finishLegacy(db);
    return db;
}
// Resolve symlinked parents even when the final database has not been created.
fn canonical(c: capture.Context, path: []const u8) anyerror![]const u8 {
    return Dir.cwd().realPathFileAlloc(c.io, path, c.a) catch |err| switch (err) {
        error.FileNotFound => try std.fs.path.join(c.a, &.{ try canonical(c, std.fs.path.dirname(path) orelse return err), std.fs.path.basename(path) }),
        else => return err,
    };
}
fn run(init: std.process.Init) !void {
    const c = capture.Context{ .io = init.io, .a = init.arena.allocator() };
    const args = try init.minimal.args.toSlice(c.a);
    const out = std.Io.File.stdout();
    if (args.len == 2 and eq(u8, args[1], "--help")) return out.writeStreamingAll(c.io, usage);
    if (args.len == 2 and eq(u8, args[1], "--version")) return out.writeStreamingAll(c.io, "planar 0.1.0-native.6\n");
    const o = try Options.parse(args[1..]);
    var mutation = if (o.work_cmd) |cmd| try work.parse(c.a, cmd, o.work_argv) else null;
    const cwd = try std.process.currentPathAlloc(c.io, c.a);
    if (o.work_cmd == .@"record-commit") {
        const m = &mutation.?;
        m.repo = try canonical(c, try std.fs.path.resolve(c.a, &.{ cwd, m.repo.? }));
        m.subject = m.subject[0 .. std.mem.indexOfAny(u8, m.subject, "\r\n") orelse m.subject.len];
    }
    const requested = if (o.directory) |dir| try std.fs.path.resolve(c.a, &.{ cwd, dir, "ledger.db" }) else try std.fs.path.resolve(c.a, &.{ cwd, o.database.? });
    const file = try canonical(c, requested);
    const parent = std.fs.path.dirname(file) orelse return error.Usage;
    const standard = eq(u8, std.fs.path.basename(file), "ledger.db");
    const dir = if (standard) parent else try std.fmt.allocPrint(c.a, "{s}.receipts", .{file});
    var packet_path: ?[]const u8 = null;
    if (o.work_cmd == .transfer) {
        const raw = mutation.?.out.?;
        const base = try canonical(c, std.fs.path.dirname(raw) orelse ".");
        packet_path = try std.fs.path.resolve(c.a, &.{ base, std.fs.path.basename(raw) });
        const dest = try canonical(c, packet_path.?);
        if (eq(u8, dest, dir) or std.mem.startsWith(u8, dest, try std.mem.concat(c.a, u8, &.{ dir, "/" }))) return error.PacketInsideLedger;
        for ([_][]const u8{ "", "-wal", "-shm", "-journal" }) |suffix| {
            if (eq(u8, dest, try std.mem.concat(c.a, u8, &.{ file, suffix }))) return error.UnsafePacketDestination;
        }
    }
    const pending = try std.fs.path.join(c.a, &.{ dir, "pending" });
    if (eq(u8, o.command, "setup-hooks")) {
        if (!standard) return error.NonstandardHookDatabase;
        const message = try c.child(&.{ "/bin/sh", "-c", @embedFile("setup.sh"), "planar", o.repo.?, try std.process.executablePathAlloc(c.io, c.a), dir, if (o.dry) "yes" else "no" });
        try out.writeStreamingAll(c.io, message);
        return out.writeStreamingAll(c.io, "\n");
    }
    if (eq(u8, o.command, "capture-head")) return capture.publish(c, pending);
    try Dir.cwd().createDirPath(c.io, parent);
    const db = try openLedger(c, try c.a.dupeSentinel(u8, file, 0), o.migrate_down);
    defer db.close();
    if (eq(u8, o.command, "migrate")) {
        try db.exec("COMMIT");
        return;
    }
    if (o.snapshot) |source| try @import("snapshot.zig").load(c, db, source, eq(u8, o.command, "restore"));
    try capture.drain(c, db, pending, mutation != null);
    if (o.snapshot != null) {
        try db.exec("COMMIT");
        if (o.json) try out.writeStreamingAll(c.io, "null\n");
        return;
    }
    if (o.work_cmd) |cmd| {
        var result = try work.execute(c, db, cmd, mutation.?);
        try db.exec("COMMIT");
        if (cmd == .transfer) {
            try @import("queries.zig").writeJson(c, packet_path.?, result);
            result = try std.json.Stringify.valueAlloc(c.a, mutation.?.out.?, .{});
        }
        if (!o.json and eq(u8, result, "null")) return;
        const value = (try std.json.parseFromSlice(std.json.Value, c.a, result, .{})).value;
        const rendered = if (o.json) result else switch (value) {
            .string => value.string,
            .object => try std.json.Stringify.valueAlloc(c.a, value, .{ .whitespace = .indent_2 }),
            else => result,
        };
        try out.writeStreamingAll(c.io, rendered);
        return out.writeStreamingAll(c.io, "\n");
    }
    const queries = @import("queries.zig");
    if (eq(u8, o.command, "export")) {
        const stamp = try db.scalar(c.a, "SELECT strftime('%Y-%m-%dT%H-%M-%SZ','now')", &.{});
        const dest = o.destination orelse try std.fmt.allocPrint(c.a, "{s}/export-{s}.json", .{ dir, stamp });
        const resolved = try canonical(c, try std.fs.path.resolve(c.a, &.{ cwd, dest }));
        for ([_][]const u8{ "", "-wal", "-shm", "-journal" }) |suffix| {
            if (eq(u8, resolved, try std.mem.concat(c.a, u8, &.{ file, suffix }))) return error.UnsafeExportDestination;
        }
        try queries.writeExport(c, db, dest);
        const printed = if (o.json) try std.json.Stringify.valueAlloc(c.a, dest, .{}) else dest;
        try out.writeStreamingAll(c.io, printed);
        return out.writeStreamingAll(c.io, "\n");
    }
    const is_orient = eq(u8, o.command, "orient");
    const result = if (!is_orient) try queries.read(c, db, o.command, o.all, o.item, o.unattached) else try db.scalar(c.a, @embedFile("rows.sql") ++ @embedFile("orient.sql"), &.{ file, o.events });
    try db.exec("COMMIT");
    var parsed = try std.json.parseFromSlice(std.json.Value, c.a, result, .{});
    if (o.search) |term| try queries.filter(c, &parsed.value, term);
    if (is_orient and !o.offline) try @import("view.zig").checkPrs(c, &parsed.value);
    if (o.json) {
        try out.writeStreamingAll(c.io, try std.json.Stringify.valueAlloc(c.a, parsed.value, .{}));
        try out.writeStreamingAll(c.io, "\n");
    } else try @import("view.zig").show(c, parsed.value);
}
extern fn umask(mode: std.posix.mode_t) std.posix.mode_t;
pub fn main(init: std.process.Init) void {
    _ = umask(0o077);
    run(init) catch |err| {
        std.log.err("planar: {s}", .{@errorName(err)});
        if (err == error.Usage) std.Io.File.stderr().writeStreamingAll(init.io, usage) catch std.process.exit(2);
        std.process.exit(if (err == error.Usage) 2 else 1);
    };
}
