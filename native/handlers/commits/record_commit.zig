//! The `record-commit` verb, run by the Git hooks: record a commit as an
//! unclaimed event, once.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "record-commit",
    .desc = "Record a commit as an unclaimed event",
    .flags = &.{
        .{ .long = "--repo", .kind = .path, .required = true, .value_name = "PATH", .desc = "The repository" },
        .{ .long = "--commit", .kind = .string, .required = true, .value_name = "SHA", .desc = "The full commit hash" },
        .{ .long = "--subject", .kind = .string, .default = .{ .string = "" }, .value_name = "TEXT", .desc = "The subject; only its first line is kept" },
        .{ .long = "--branch", .kind = .string, .value_name = "NAME", .desc = "The branch" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger record-commit --repo ../planar --commit 571745d --branch main" },
    } },
};

/// The repository is recorded as its canonical path, and the subject up to
/// its first line break.
pub fn run(ctx: *Context, args: anytype) !void {
    const a = ctx.c.a;
    const repo = try session.canonical(ctx.c, try std.fs.path.resolve(a, &.{ ctx.cwd, args.repo }));
    const subject = args.subject[0 .. std.mem.indexOfAny(u8, args.subject, "\r\n") orelse args.subject.len];
    const result = try session.runWork(ctx.*, args.directory, args.database, .@"record-commit", .{
        .repo = repo,
        .commit = args.commit,
        .subject = subject,
        .branch = args.branch,
    });
    try output.workResult(ctx.*, args.json, result);
}

test "record-commit parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .record_commit);
    try std.testing.expectEqualStrings("571745d", args.commit);
    try std.testing.expectEqualStrings("", args.subject);
    try std.testing.expectEqualStrings("main", args.branch.?);
}
