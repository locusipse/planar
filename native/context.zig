//! What every command needs besides its arguments: I/O and the arena
//! allocator (as the `capture.Context` domain code takes), standard output
//! and the current directory, resolved once. `main` builds one and passes it
//! down; nothing reads these from globals.
const std = @import("std");
const capture = @import("capture.zig");

pub const Context = struct {
    c: capture.Context,
    out: std.Io.File,
    cwd: []const u8,

    pub fn init(io: std.Io, a: std.mem.Allocator) !Context {
        return .{
            .c = .{ .io = io, .a = a },
            .out = std.Io.File.stdout(),
            .cwd = try std.process.currentPathAlloc(io, a),
        };
    }

    /// Write `bytes` to standard output, unbuffered.
    pub fn write(ctx: Context, bytes: []const u8) !void {
        try ctx.out.writeStreamingAll(ctx.c.io, bytes);
    }
};
