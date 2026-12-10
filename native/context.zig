//! What every handler needs besides its arguments: I/O and the arena
//! allocator (as the `capture.Context` domain code takes), the standard
//! output writer and the current directory, resolved once. `main` builds
//! one and passes it down; nothing reads these from globals.
const std = @import("std");
const capture = @import("capture.zig");

pub const Context = struct {
    c: capture.Context,
    out: *std.Io.Writer,
    cwd: []const u8,
    /// `--ledger` or `PLANAR_LEDGER`, when the command line names the ledger
    /// that way; `session.paths` resolves it.
    ledger: ?[]const u8 = null,

    pub fn init(io: std.Io, a: std.mem.Allocator, out: *std.Io.Writer) !Context {
        return .{
            .c = .{ .io = io, .a = a },
            .out = out,
            .cwd = try std.process.currentPathAlloc(io, a),
        };
    }

    /// Write `bytes` to standard output.
    pub fn write(ctx: Context, bytes: []const u8) !void {
        try ctx.out.writeAll(bytes);
    }
};
