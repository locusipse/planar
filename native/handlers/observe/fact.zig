//! The `fact set` and `fact unset` verbs: record what a source says about a
//! key, or take it back. Planar reads no document and calls no forge; the
//! tools that know a fact record it.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const session = @import("../../session.zig");
const observe = @import("../../observe.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

pub const set = struct {
    pub const cmd: cli.Cmd = .{
        .name = "set",
        .desc = "Record what a source says about a key, replacing its earlier value",
        .flags = &.{
            .{ .long = "--source", .kind = .string, .required = true, .value_name = "NAME", .desc = "Where the value comes from" },
            .{ .long = "--observed", .kind = .bool, .default = .{ .bool = false }, .desc = "The source observes the thing itself; without it the source declares the value" },
        },
        .positionals = &.{
            .{ .name = "key", .desc = "What the fact is about, such as repo/etcli-go/visibility" },
            .{ .name = "value", .desc = "What the source says" },
        },
        .doc = .{ .examples = &.{
            .{ .command = "planar --directory .ledger fact set repo/etcli-go/visibility public --source github --observed" },
        } },
    };

    pub fn run(ctx: *Context, args: anytype) !void {
        const db = try session.openWriting(ctx.*, args.directory, args.database);
        defer db.close();
        try observe.setFact(ctx.c, db, args.key, args.value, args.source, args.observed);
        try db.exec("COMMIT");
        try output.workResult(ctx.*, args.json, "null");
    }
};

pub const unset = struct {
    pub const cmd: cli.Cmd = .{
        .name = "unset",
        .desc = "Remove what a source says about a key",
        .flags = &.{
            .{ .long = "--source", .kind = .string, .required = true, .value_name = "NAME", .desc = "Whose value to remove" },
        },
        .positionals = &.{
            .{ .name = "key", .desc = "What the fact is about" },
        },
        .doc = .{ .examples = &.{
            .{ .command = "planar --directory .ledger fact unset repo/etcli-go/visibility --source workspace.toml" },
        } },
    };

    pub fn run(ctx: *Context, args: anytype) !void {
        const db = try session.openWriting(ctx.*, args.directory, args.database);
        defer db.close();
        try observe.unsetFact(ctx.c, db, args.key, args.source);
        try db.exec("COMMIT");
        try output.workResult(ctx.*, args.json, "null");
    }
};

test "fact parses its examples" {
    const put = try handlers.parseExample(set.cmd, 0, .fact_set);
    try std.testing.expectEqualStrings("repo/etcli-go/visibility", put.key);
    try std.testing.expectEqualStrings("public", put.value);
    try std.testing.expectEqualStrings("github", put.source);
    try std.testing.expect(put.observed);
    const drop = try handlers.parseExample(unset.cmd, 0, .fact_unset);
    try std.testing.expectEqualStrings("workspace.toml", drop.source);
}
