//! The `setup-hooks` verb: install the Git hooks that publish commit
//! receipts for this ledger into a repository. Opens no ledger.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "setup-hooks",
    .desc = "Install the commit-capture Git hooks in a repository",
    .flags = &.{
        .{ .long = "--repo", .kind = .path, .required = true, .value_name = "PATH", .desc = "The repository" },
        .{ .long = "--dry-run", .kind = .bool, .default = .{ .bool = false }, .desc = "Say what would change and change nothing" },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger setup-hooks --repo ../planar --dry-run" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    const c = ctx.c;
    const p = try session.paths(ctx.*, args.directory, args.database);
    if (!p.standard) return error.NonstandardHookDatabase;
    const exe = try std.process.executablePathAlloc(c.io, c.a);
    const message = try c.child(&.{ "/bin/sh", "-c", @embedFile("../../setup.sh"), "planar", args.repo, exe, p.dir, if (args.dry_run) "yes" else "no" });
    try ctx.write(message);
    try ctx.write("\n");
}

test "setup-hooks parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .setup_hooks);
    try std.testing.expectEqualStrings("../planar", args.repo);
    try std.testing.expect(args.dry_run);
}
