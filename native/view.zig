//! Human-readable output: prints work items, problems and events to a
//! writer (standard output, through the context), and adds pull request state problems found through `gh`. It never writes
//! to the ledger.
const std = @import("std");
const Context = @import("capture.zig").Context;
const V = std.json.Value;
fn text(v: V, key: []const u8) []const u8 {
    return v.object.get(key).?.string;
}
fn print(out: *std.Io.Writer, comptime fmt: []const u8, args: anytype) !void {
    try out.print(fmt, args);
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
/// Add a problem for each repository the scan could not read.
pub fn scanProblems(c: Context, root: *V, scanned: []const @import("observe.zig").Result) !void {
    const problems = root.object.getPtr("problems").?;
    for (scanned) |result| {
        const message = result.@"error" orelse continue;
        const data = try std.json.Stringify.valueAlloc(c.a, .{ .item = null, .kind = "scan", .detail = try std.fmt.allocPrint(c.a, "cannot scan {s}: {s}", .{ result.clone, message }) }, .{});
        try problems.array.append((try std.json.parseFromSlice(V, c.a, data, .{})).value);
    }
}
fn fact(out: *std.Io.Writer, v: V) !void {
    try print(out, "{s}{s}\n", .{ text(v, "key"), if (v.object.get("drift").?.bool) " (drift)" else "" });
    for (v.object.get("sources").?.array.items) |source| {
        try print(out, "  {s} ({s}): {s} (set {s})\n", .{ text(source, "source"), if (source.object.get("observed").?.bool) "observed" else "declared", text(source, "value"), text(source, "set") });
    }
}
fn event(out: *std.Io.Writer, v: V) !void {
    try print(out, "{s} {s}", .{ text(v, "time"), text(v, "actor") });
    for ([_][]const u8{ "repo", "branch", "commit_hash" }) |key| {
        const val = v.object.get(key).?;
        if (val == .string and val.string.len > 0) try print(out, " {s}", .{val.string});
    }
    const item = v.object.get("work_item_id").?;
    if (item == .integer) try print(out, " #{d}", .{item.integer});
    try print(out, " {s}\n", .{text(v, "summary")});
}
pub fn show(out: *std.Io.Writer, root: V) !void {
    if (root.object.get("facts")) |found| {
        for (found.array.items) |entry| try fact(out, entry);
        return;
    }
    if (root.object.get("repositories")) |repos| {
        for (repos.array.items) |repo| {
            if (repo.object.get("recorded")) |recorded| {
                const failed = repo.object.get("error").?;
                if (failed == .string) {
                    try print(out, "{s}: {s}\n", .{ text(repo, "clone"), failed.string });
                } else if (repo.object.get("baseline").?.bool) {
                    try print(out, "{s}: baseline\n", .{text(repo, "clone")});
                } else try print(out, "{s}: {d} recorded\n", .{ text(repo, "clone"), recorded.integer });
            } else {
                const scanned = repo.object.get("scanned").?;
                try print(out, "{s} (added {s}, scanned {s})\n", .{ text(repo, "clone"), text(repo, "added"), if (scanned == .string) scanned.string else "never" });
            }
        }
        return;
    }
    for (root.object.get("work_items").?.array.items) |item| {
        try print(out, "#{d} [{s}] {s}\n  Updated {s}  Next: {s}\n", .{ item.object.get("id").?.integer, text(item, "status"), text(item, "title"), text(item, "updated"), text(item, "next_step") });
        for (item.object.get("repos").?.array.items) |repo| try print(out, "  Repository: {s}\n", .{repo.string});
        for (item.object.get("prs").?.array.items) |pr| try print(out, "  PR: {s}\n", .{pr.string});
        if (item.object.get("part_of")) |p| try print(out, "  Part of {s}#{d}\n", .{ text(p, "home"), p.object.get("target").?.integer });
        if (item.object.get("transferred_to")) |dest| try print(out, "  Transferred to {s}\n", .{dest.string});
        if (item.object.get("claim")) |p| try print(out, "  Held by {s} until {s}\n", .{ text(p, "holder"), text(p, "expires") });
        if (item.object.get("blocked_by")) |arr| for (arr.array.items) |p| {
            try print(out, "  Blocked by {s}#{d}\n", .{ text(p, "home"), p.object.get("target").?.integer });
        };
        for (item.object.get("links").?.array.items) |p| try print(out, "  {s}: {s}\n", .{ text(p, "kind"), text(p, "target") });
    }
    if (root.object.contains("problems")) {
        try print(out, "{s}\n", .{if (root.object.get("pr_check").?.bool) "Problems" else "Problems (pull request states unchecked)"});
        for (root.object.get("problems").?.array.items) |p| {
            const item = p.object.get("item").?;
            if (item == .integer) try print(out, "#{d} {s}\n", .{ item.integer, text(p, "detail") }) else try print(out, "{s}\n", .{text(p, "detail")});
        }
        try print(out, "Unclaimed commits of the last day\n", .{});
        for (root.object.get("unclaimed_commits").?.array.items) |e| try event(out, e);
        try print(out, "Drift\n", .{});
        for (root.object.get("drift").?.array.items) |entry| try fact(out, entry);
    }
    if (!root.object.contains("events")) return;
    try print(out, "Events\n", .{});
    for (root.object.get("events").?.array.items) |e| try event(out, e);
}
