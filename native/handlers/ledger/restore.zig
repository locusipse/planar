//! The `restore` verb: load an export into a new home after the previous
//! home has gone offline for good, which the operator states with a flag.
const std = @import("std");
const cli = @import("cli");
const Context = @import("../../context.zig").Context;
const handlers = @import("../../handlers.zig");

pub const cmd: cli.Cmd = .{
    .name = "restore",
    .desc = "Restore an export as this ledger's new home",
    .flags = &.{
        .{ .long = "--previous-home-offline", .kind = .bool, .default = .{ .bool = false }, .desc = "State that the previous home will not be used again" },
    },
    .positionals = &.{
        .{ .name = "file", .kind = .path, .desc = "The export to restore" },
    },
    .flag_groups = &.{
        .{ .name = "confirm", .mode = .required_exactly_one, .flags = &.{"--previous-home-offline"} },
    },
    .doc = .{ .examples = &.{
        .{ .command = "planar --directory .ledger restore backup.json --previous-home-offline" },
    } },
};

pub fn run(ctx: *Context, args: anytype) !void {
    try @import("import.zig").load(ctx, args.directory, args.database, args.json, args.file, true);
}

test "restore parses its examples" {
    const args = try handlers.parseExample(cmd, 0, .restore);
    try std.testing.expectEqualStrings("backup.json", args.file);
    try std.testing.expect(args.previous_home_offline);
}
