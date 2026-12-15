//! The `repo add`, `repo remove` and `repo list` verbs: choose the
//! repositories whose commits the ledger scans.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const observe = @import("../../observe.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const add = struct {
    pub const cmd: cli.Cmd = .{
        .name = "add",
        .desc = "Scan a repository for commits at every orient and sync",
        .positionals = &.{
            .{ .name = "path", .kind = .path, .desc = "Any checkout of the repository; the ledger keeps its clone" },
        },
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger repo add ../planar" }} },
    };

    pub fn run(ctx: *Context, args: anytype) !void {
        const db = try session.openWriting(ctx.*, args.directory, args.database);
        defer db.close();
        const clone = try observe.addRepo(ctx.c, db, try session.resolvePath(ctx.*, args.path));
        try db.exec("COMMIT");
        try output.path(ctx.*, args.json, clone);
    }
};

pub const remove = struct {
    pub const cmd: cli.Cmd = .{
        .name = "remove",
        .desc = "Stop scanning a repository; its recorded commits stay",
        .positionals = &.{
            .{ .name = "path", .kind = .path, .desc = "Any checkout of the repository, or the clone's path once it is gone" },
        },
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger repo remove ../planar" }} },
    };

    pub fn run(ctx: *Context, args: anytype) !void {
        const db = try session.openWriting(ctx.*, args.directory, args.database);
        defer db.close();
        const clone = try observe.removeRepo(ctx.c, db, try session.resolvePath(ctx.*, args.path));
        try db.exec("COMMIT");
        try output.path(ctx.*, args.json, clone);
    }
};

pub const list = struct {
    pub const cmd: cli.Cmd = .{
        .name = "list",
        .desc = "List the repositories the ledger scans",
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger repo list" }} },
    };

    pub fn run(ctx: *Context, args: anytype) !void {
        const db = try session.openWriting(ctx.*, args.directory, args.database);
        defer db.close();
        const result = try observe.listRepos(ctx.c, db);
        try db.exec("COMMIT");
        const parsed = try std.json.parseFromSlice(std.json.Value, ctx.c.a, result, .{});
        try output.rows(ctx.*, args.json, parsed.value);
    }
};

test "repo parses its examples" {
    const added = try handlers.parseExample(add.cmd, 0, .repo_add);
    try std.testing.expectEqualStrings("../planar", added.path);
    const removed = try handlers.parseExample(remove.cmd, 0, .repo_remove);
    try std.testing.expectEqualStrings("../planar", removed.path);
    const listed = try handlers.parseExample(list.cmd, 0, .repo_list);
    try std.testing.expectEqualStrings(".ledger", listed.directory.?);
}
