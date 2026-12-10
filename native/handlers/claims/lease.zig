//! The lease verbs `claim`, `renew`, `release` and `complete`: take a
//! timed claim on a work item, extend it, give it up, or finish the item.
//! One file, as they share their flags and their checks.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const work = @import("../../work.zig");
const session = @import("../../session.zig");
const output = @import("../../output.zig");
const handlers = @import("../../handlers.zig");

const holder_flag: cli.Flag = .{ .long = "--holder", .kind = .string, .required = true, .value_name = "NAME", .desc = "Who holds the claim" };
const generation_flag: cli.Flag = .{ .long = "--generation", .kind = .int, .required = true, .value_name = "N", .desc = "The claim's generation, as claim printed it" };
const seconds_flag: cli.Flag = .{ .long = "--seconds", .kind = .int, .default = .{ .int = 900 }, .value_name = "N", .desc = "How long the claim lasts, 1 to 31536000" };
const note_flag: cli.Flag = .{ .long = "--note", .kind = .string, .value_name = "TEXT", .desc = "A note, which also becomes the next step" };
const item_positional: cli.Positional = .{ .name = "item", .kind = .int, .desc = "The work item's ID" };

fn lease(ctx: *Context, comptime verb: work.Command, args: anytype, fields: work.Args) !void {
    try work.checkLease(fields);
    const result = try session.runWork(ctx.*, args.directory, args.database, verb, fields);
    try output.workResult(ctx.*, args.json, result);
}

pub const claim = struct {
    pub const cmd: cli.Cmd = .{
        .name = "claim",
        .desc = "Claim a work item for a while",
        .flags = &.{ holder_flag, seconds_flag },
        .positionals = &.{item_positional},
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger claim 3 --holder claude --seconds 600" }} },
    };
    pub fn run(ctx: *Context, args: anytype) !void {
        try lease(ctx, .claim, args, .{ .item = args.item, .holder = args.holder, .seconds = args.seconds });
    }
};

pub const renew = struct {
    pub const cmd: cli.Cmd = .{
        .name = "renew",
        .desc = "Extend a claim",
        .flags = &.{ holder_flag, generation_flag, seconds_flag, note_flag },
        .positionals = &.{item_positional},
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger renew 3 --holder claude --generation 1" }} },
    };
    pub fn run(ctx: *Context, args: anytype) !void {
        try lease(ctx, .renew, args, .{ .item = args.item, .holder = args.holder, .generation = args.generation, .seconds = args.seconds, .note = args.note });
    }
};

pub const release = struct {
    pub const cmd: cli.Cmd = .{
        .name = "release",
        .desc = "Give up a claim",
        .flags = &.{ holder_flag, generation_flag, note_flag },
        .positionals = &.{item_positional},
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger release 3 --holder claude --generation 1 --note handed-off" }} },
    };
    pub fn run(ctx: *Context, args: anytype) !void {
        try lease(ctx, .release, args, .{ .item = args.item, .holder = args.holder, .generation = args.generation, .note = args.note });
    }
};

pub const complete = struct {
    pub const cmd: cli.Cmd = .{
        .name = "complete",
        .desc = "Finish a claimed work item",
        .flags = &.{ holder_flag, generation_flag, note_flag },
        .positionals = &.{item_positional},
        .doc = .{ .examples = &.{.{ .command = "planar --directory .ledger complete 3 --holder claude --generation 1" }} },
    };
    pub fn run(ctx: *Context, args: anytype) !void {
        try lease(ctx, .complete, args, .{ .item = args.item, .holder = args.holder, .generation = args.generation, .note = args.note });
    }
};

test "the lease verbs parse their examples" {
    const c = try handlers.parseExample(claim.cmd, 0, .claim);
    try std.testing.expectEqual(3, c.item);
    try std.testing.expectEqualStrings("claude", c.holder);
    try std.testing.expectEqual(600, c.seconds);
    const r = try handlers.parseExample(renew.cmd, 0, .renew);
    try std.testing.expectEqual(1, r.generation);
    try std.testing.expectEqual(900, r.seconds);
    const l = try handlers.parseExample(release.cmd, 0, .release);
    try std.testing.expectEqualStrings("handed-off", l.note.?);
    const d = try handlers.parseExample(complete.cmd, 0, .complete);
    try std.testing.expectEqual(null, d.note);
}
