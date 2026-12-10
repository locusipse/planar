//! How command results reach standard output: a work verb's JSON result, a
//! written file's path, and the rows of `orient`, `list` and `history`. With
//! `--json` each is one line of JSON; otherwise it is text for people.
const std = @import("std");
const Context = @import("context.zig").Context;

/// Print a work verb's JSON result: verbatim with `--json`; otherwise a
/// string as text, an object indented, and nothing for `null`.
pub fn workResult(ctx: Context, json: bool, result: []const u8) !void {
    if (!json and std.mem.eql(u8, result, "null")) return;
    const a = ctx.c.a;
    const value = (try std.json.parseFromSlice(std.json.Value, a, result, .{})).value;
    const rendered = if (json) result else switch (value) {
        .string => value.string,
        .object => try std.json.Stringify.valueAlloc(a, value, .{ .whitespace = .indent_2 }),
        else => result,
    };
    try ctx.write(rendered);
    try ctx.write("\n");
}

/// Print the path of a file a command wrote, as a JSON string with `--json`.
pub fn path(ctx: Context, json: bool, dest: []const u8) !void {
    const printed = if (json) try std.json.Stringify.valueAlloc(ctx.c.a, dest, .{}) else dest;
    try ctx.write(printed);
    try ctx.write("\n");
}

/// Print query rows: one line of JSON with `--json`, else the text view.
pub fn rows(ctx: Context, json: bool, value: std.json.Value) !void {
    if (json) {
        try ctx.write(try std.json.Stringify.valueAlloc(ctx.c.a, value, .{}));
        try ctx.write("\n");
    } else try @import("view.zig").show(ctx.out, value);
}
