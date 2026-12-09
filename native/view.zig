//! Human-readable output: prints work items, problems and events to stdout,
//! and adds pull request state problems found through `gh`. It never writes
//! to the ledger.
const std = @import("std");
const Context = @import("capture.zig").Context;
const V = std.json.Value;
fn text(v: V, key: []const u8) []const u8 {
    return v.object.get(key).?.string;
}
fn print(c: Context, comptime fmt: []const u8, args: anytype) !void {
    try std.Io.File.stdout().writeStreamingAll(c.io, try std.fmt.allocPrint(c.a, fmt, args));
}
fn gh(c: Context, args: []const []const u8) !?[]const u8 {
    const r = std.process.run(c.a, c.io, .{ .argv = args, .timeout = .{ .duration = .{ .raw = .fromSeconds(10), .clock = .awake } } }) catch return null;
    if (r.term != .exited or r.term.exited != 0) return null;
    return std.mem.trimEnd(u8, r.stdout, "\r\n");
}
pub fn checkPrs(c: Context, root: *V) !void {
    if (try gh(c, &.{ "gh", "auth", "status" }) == null) return;
    try root.object.put(c.a, "pr_check", .{ .bool = true });
    const problems = root.object.getPtr("problems").?;
    for (root.object.get("work_items").?.array.items) |item| for (item.object.get("prs").?.array.items) |pr| {
        if (!std.mem.startsWith(u8, pr.string, "https://github.com/")) continue;
        const state = try gh(c, &.{ "gh", "pr", "view", pr.string, "--json", "state", "--jq", ".state" }) orelse continue;
        const end = if (std.mem.eql(u8, state, "MERGED")) "merged" else if (std.mem.eql(u8, state, "CLOSED")) "closed" else continue;
        const data = try std.json.Stringify.valueAlloc(c.a, .{ .item = item.object.get("id").?.integer, .kind = try std.fmt.allocPrint(c.a, "pr-{s}", .{end}), .detail = try std.fmt.allocPrint(c.a, "{s} is {s} but the work item is {s}", .{ pr.string, end, text(item, "status") }) }, .{});
        try problems.array.append((try std.json.parseFromSlice(V, c.a, data, .{})).value);
    };
}
fn event(c: Context, v: V) !void {
    try print(c, "{s} {s}", .{ text(v, "time"), text(v, "actor") });
    for ([_][]const u8{ "repo", "branch", "commit_hash" }) |key| {
        const val = v.object.get(key).?;
        if (val == .string and val.string.len > 0) try print(c, " {s}", .{val.string});
    }
    const item = v.object.get("work_item_id").?;
    if (item == .integer) try print(c, " #{d}", .{item.integer});
    try print(c, " {s}\n", .{text(v, "summary")});
}
pub fn show(c: Context, root: V) !void {
    for (root.object.get("work_items").?.array.items) |item| {
        try print(c, "#{d} [{s}] {s}\n  Updated {s}  Next: {s}\n", .{ item.object.get("id").?.integer, text(item, "status"), text(item, "title"), text(item, "updated"), text(item, "next_step") });
        for (item.object.get("repos").?.array.items) |repo| try print(c, "  Repository: {s}\n", .{repo.string});
        for (item.object.get("prs").?.array.items) |pr| try print(c, "  PR: {s}\n", .{pr.string});
        if (item.object.get("part_of")) |p| try print(c, "  Part of {s}#{d}\n", .{ text(p, "home"), p.object.get("target").?.integer });
        if (item.object.get("transferred_to")) |dest| try print(c, "  Transferred to {s}\n", .{dest.string});
        if (item.object.get("claim")) |p| try print(c, "  Held by {s} until {s}\n", .{ text(p, "holder"), text(p, "expires") });
        if (item.object.get("blocked_by")) |arr| for (arr.array.items) |p| {
            try print(c, "  Blocked by {s}#{d}\n", .{ text(p, "home"), p.object.get("target").?.integer });
        };
        for (item.object.get("links").?.array.items) |p| try print(c, "  {s}: {s}\n", .{ text(p, "kind"), text(p, "target") });
    }
    if (root.object.contains("problems")) {
        try print(c, "{s}\n", .{if (root.object.get("pr_check").?.bool) "Problems" else "Problems (pull request states unchecked)"});
        for (root.object.get("problems").?.array.items) |p| try print(c, "#{d} {s}\n", .{ p.object.get("item").?.integer, text(p, "detail") });
        try print(c, "Unclaimed commits of the last day\n", .{});
        for (root.object.get("unclaimed_commits").?.array.items) |e| try event(c, e);
    }
    if (!root.object.contains("events")) return;
    try print(c, "Events\n", .{});
    for (root.object.get("events").?.array.items) |e| try event(c, e);
}
