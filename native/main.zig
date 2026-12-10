const std = @import("std");
const capture = @import("capture.zig");
const work = @import("work.zig");
const session = @import("session.zig");
const output = @import("output.zig");
const Context = @import("context.zig").Context;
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
fn run(init: std.process.Init) !void {
    const ctx = try Context.init(init.io, init.arena.allocator());
    const c = ctx.c;
    const args = try init.minimal.args.toSlice(c.a);
    if (args.len == 2 and eq(u8, args[1], "--help")) return ctx.write(usage);
    if (args.len == 2 and eq(u8, args[1], "--version")) return ctx.write("planar 0.1.0-native.6\n");
    const o = try Options.parse(args[1..]);
    var mutation = if (o.work_cmd) |cmd| try work.parse(c.a, cmd, o.work_argv) else null;
    if (o.work_cmd == .@"record-commit") {
        const m = &mutation.?;
        m.repo = try session.canonical(c, try std.fs.path.resolve(c.a, &.{ ctx.cwd, m.repo.? }));
        m.subject = m.subject[0 .. std.mem.indexOfAny(u8, m.subject, "\r\n") orelse m.subject.len];
    }
    const p = try session.paths(ctx, o.directory, o.database);
    const packet_path = if (o.work_cmd == .transfer) try session.packetPath(ctx, p, mutation.?.out.?) else null;
    if (eq(u8, o.command, "setup-hooks")) {
        if (!p.standard) return error.NonstandardHookDatabase;
        const message = try c.child(&.{ "/bin/sh", "-c", @embedFile("setup.sh"), "planar", o.repo.?, try std.process.executablePathAlloc(c.io, c.a), p.dir, if (o.dry) "yes" else "no" });
        try ctx.write(message);
        return ctx.write("\n");
    }
    if (eq(u8, o.command, "capture-head")) return capture.publish(c, p.pending);
    const db = try session.open(ctx, p, o.migrate_down);
    defer db.close();
    if (eq(u8, o.command, "migrate")) {
        try db.exec("COMMIT");
        return;
    }
    if (o.snapshot) |source| try @import("snapshot.zig").load(c, db, source, eq(u8, o.command, "restore"));
    try session.drain(ctx, db, p, mutation != null);
    if (o.snapshot != null) {
        try db.exec("COMMIT");
        if (o.json) try ctx.write("null\n");
        return;
    }
    if (o.work_cmd) |cmd| {
        var result = try work.execute(c, db, cmd, mutation.?);
        try db.exec("COMMIT");
        if (cmd == .transfer) {
            try @import("queries.zig").writeJson(c, packet_path.?, result);
            result = try std.json.Stringify.valueAlloc(c.a, mutation.?.out.?, .{});
        }
        return output.workResult(ctx, o.json, result);
    }
    const queries = @import("queries.zig");
    if (eq(u8, o.command, "export")) {
        const stamp = try db.scalar(c.a, "SELECT strftime('%Y-%m-%dT%H-%M-%SZ','now')", &.{});
        const dest = o.destination orelse try std.fmt.allocPrint(c.a, "{s}/export-{s}.json", .{ p.dir, stamp });
        try session.checkExportPath(ctx, p, dest);
        try queries.writeExport(c, db, dest);
        return output.path(ctx, o.json, dest);
    }
    const is_orient = eq(u8, o.command, "orient");
    const result = if (!is_orient) try queries.read(c, db, o.command, o.all, o.item, o.unattached) else try db.scalar(c.a, @embedFile("rows.sql") ++ @embedFile("orient.sql"), &.{ p.file, o.events });
    try db.exec("COMMIT");
    var parsed = try std.json.parseFromSlice(std.json.Value, c.a, result, .{});
    if (o.search) |term| try queries.filter(c, &parsed.value, term);
    if (is_orient and !o.offline) try @import("view.zig").checkPrs(c, &parsed.value);
    try output.rows(ctx, o.json, parsed.value);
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
