//! The steps commands share around the ledger database: resolving where the
//! ledger and its receipts live, checking output destinations against it,
//! opening it inside an immediate transaction with its version checks and
//! migrations, and draining pending commit receipts. No command-line parsing.
const std = @import("std");
const capture = @import("capture.zig");
const Db = @import("sqlite.zig").Db;
const Context = @import("context.zig").Context;
const work = @import("work.zig");
const Dir = std.Io.Dir;
const eq = std.mem.eql;

/// Where one ledger lives.
pub const Paths = struct {
    /// The database file, canonical.
    file: []const u8,
    /// The directory holding it.
    parent: []const u8,
    /// The ledger's directory: `parent` for a standard `ledger.db`,
    /// otherwise `<file>.receipts`.
    dir: []const u8,
    /// Pending commit receipts.
    pending: []const u8,
    /// Whether the file is named `ledger.db`.
    standard: bool,
};

/// Resolve the ledger named by `--directory`, `--database` or `--ledger`
/// (`ctx.ledger`), exactly one of which is set, against the current
/// directory. `--ledger` is a directory or a database file, whichever exists;
/// a path that is neither is `LedgerNotFound`.
pub fn paths(ctx: Context, directory_flag: ?[]const u8, database_flag: ?[]const u8) !Paths {
    const a = ctx.c.a;
    var directory = directory_flag;
    var database = database_flag;
    if (directory == null and database == null) {
        const ledger = ctx.ledger orelse return error.Usage;
        const stat = Dir.cwd().statFile(ctx.c.io, ledger, .{}) catch |err| switch (err) {
            error.FileNotFound => return error.LedgerNotFound,
            else => return err,
        };
        switch (stat.kind) {
            .directory => directory = ledger,
            .file => database = ledger,
            else => return error.LedgerNotFound,
        }
    }
    const requested = if (directory) |dir| try std.fs.path.resolve(a, &.{ ctx.cwd, dir, "ledger.db" }) else try std.fs.path.resolve(a, &.{ ctx.cwd, database.? });
    const file = try canonical(ctx.c, requested);
    const parent = std.fs.path.dirname(file) orelse return error.Usage;
    const standard = eq(u8, std.fs.path.basename(file), "ledger.db");
    const dir = if (standard) parent else try std.fmt.allocPrint(a, "{s}.receipts", .{file});
    return .{
        .file = file,
        .parent = parent,
        .dir = dir,
        .pending = try std.fs.path.join(a, &.{ dir, "pending" }),
        .standard = standard,
    };
}

/// Resolve a transfer packet's destination and refuse one inside the ledger's
/// directory or on the database and its side files.
pub fn packetPath(ctx: Context, p: Paths, raw: []const u8) ![]const u8 {
    const a = ctx.c.a;
    const base = try canonical(ctx.c, std.fs.path.dirname(raw) orelse ".");
    const packet = try std.fs.path.resolve(a, &.{ base, std.fs.path.basename(raw) });
    const dest = try canonical(ctx.c, packet);
    if (eq(u8, dest, p.dir) or std.mem.startsWith(u8, dest, try std.mem.concat(a, u8, &.{ p.dir, "/" }))) return error.PacketInsideLedger;
    if (try isDatabaseFile(ctx, p, dest)) return error.UnsafePacketDestination;
    return packet;
}

/// Refuse an export destination that is the database or one of its side files.
pub fn checkExportPath(ctx: Context, p: Paths, dest: []const u8) !void {
    const resolved = try canonical(ctx.c, try std.fs.path.resolve(ctx.c.a, &.{ ctx.cwd, dest }));
    if (try isDatabaseFile(ctx, p, resolved)) return error.UnsafeExportDestination;
}

fn isDatabaseFile(ctx: Context, p: Paths, path: []const u8) !bool {
    for ([_][]const u8{ "", "-wal", "-shm", "-journal" }) |suffix| {
        if (eq(u8, path, try std.mem.concat(ctx.c.a, u8, &.{ p.file, suffix }))) return true;
    }
    return false;
}

/// Create the ledger's directory and open the database inside `BEGIN
/// IMMEDIATE`, after its version checks and migrations (`down` reverts the
/// latest one). The caller commits.
pub fn open(ctx: Context, p: Paths, down: bool) !Db {
    const c = ctx.c;
    try Dir.cwd().createDirPath(c.io, p.parent);
    const db = try Db.open(try c.a.dupeSentinel(u8, p.file, 0));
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

/// Ingest pending commit receipts. `mutation` says the command will change
/// the ledger.
pub fn drain(ctx: Context, db: Db, p: Paths, mutation: bool) !void {
    try capture.drain(ctx.c, db, p.pending, mutation);
}

/// Open the ledger for a command that writes and drain pending receipts. The
/// caller commits.
pub fn openWriting(ctx: Context, directory: ?[]const u8, database: ?[]const u8) !Db {
    const p = try paths(ctx, directory, database);
    const db = try open(ctx, p, false);
    errdefer db.close();
    try drain(ctx, db, p, true);
    return db;
}

/// Resolve `path` against the current directory and its symlinked parents.
pub fn resolvePath(ctx: Context, path: []const u8) ![]const u8 {
    return canonical(ctx.c, try std.fs.path.resolve(ctx.c.a, &.{ ctx.cwd, path }));
}

/// Run one work command against the ledger in one transaction: resolve the
/// ledger, check a transfer packet's destination, open the ledger, drain
/// receipts, execute and commit, then write a transfer's packet. Returns the
/// command's JSON result; for a transfer, the packet's path as JSON.
pub fn runWork(ctx: Context, directory: ?[]const u8, database: ?[]const u8, cmd: work.Command, args: work.Args) ![]const u8 {
    const p = try paths(ctx, directory, database);
    const packet = if (cmd == .transfer) try packetPath(ctx, p, args.out.?) else null;
    const db = try open(ctx, p, false);
    defer db.close();
    try drain(ctx, db, p, true);
    const result = try work.execute(ctx.c, db, cmd, args);
    try db.exec("COMMIT");
    if (cmd != .transfer) return result;
    try @import("queries.zig").writeJson(ctx.c, packet.?, result);
    return std.json.Stringify.valueAlloc(ctx.c.a, args.out.?, .{});
}

/// Resolve symlinked parents even when the final path has not been created.
pub fn canonical(c: capture.Context, path: []const u8) anyerror![]const u8 {
    return Dir.cwd().realPathFileAlloc(c.io, path, c.a) catch |err| switch (err) {
        error.FileNotFound => try std.fs.path.join(c.a, &.{ try canonical(c, std.fs.path.dirname(path) orelse return err), std.fs.path.basename(path) }),
        else => return err,
    };
}
