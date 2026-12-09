//! Authority transfer between ledger homes: preparing a transfer packet for a
//! work item and accepting one. It never moves a work item without a packet.
const std = @import("std");
const work = @import("work.zig");
const Text = []const u8;
const eq = std.mem.eql;

fn uuid(a: std.mem.Allocator, input: Text) !Text {
    var s = input;
    if (std.mem.startsWith(u8, s, "urn:uuid:")) s = s[9..];
    if (s.len >= 2 and s[0] == '{' and s[s.len - 1] == '}') s = s[1 .. s.len - 1];
    var digits: [32]u8 = undefined;
    var i: usize = 0;
    for (s) |ch| {
        if (ch == '-') continue;
        if (!std.ascii.isHex(ch) or i == digits.len) return error.InvalidLedgerUuid;
        digits[i] = std.ascii.toLower(ch);
        i += 1;
    }
    if (i != digits.len) return error.InvalidLedgerUuid;
    return std.fmt.allocPrint(a, "{s}-{s}-{s}-{s}-{s}", .{ digits[0..8], digits[8..12], digits[12..16], digits[16..20], digits[20..32] });
}

pub fn prepare(t: work.Tx, args: work.Args) !Text {
    const a = t.c.a;
    const source = try t.identity();
    const destination = try uuid(a, args.to.?);
    if (eq(u8, source, destination)) return error.SameLedger;
    const item = try std.fmt.allocPrint(a, "{d}", .{args.item.?});
    const prior = try t.db.scalar(a, "SELECT destination FROM departures WHERE item=?", &.{item});
    if (prior.len != 0) {
        if (!eq(u8, prior, destination)) return error.AuthorityTransferred;
        return t.db.scalar(a, "SELECT packet FROM departures WHERE item=?", &.{item});
    }
    try t.guard();
    const receipt = try t.db.scalar(a, "SELECT " ++ work.uuid_sql, &.{});
    const summary = try std.fmt.allocPrint(a, "Transferred authority to {s} ({s})", .{ destination, receipt });
    _ = try t.db.scalar(a, "UPDATE claims SET holder=NULL,expires=NULL WHERE item=?", &.{item});
    _ = try t.db.scalar(a, "INSERT INTO events(time,actor,summary,work_item_id) VALUES(?,?,?,?)", &.{ t.at, args.holder orelse "human", summary, item });
    const packet = try t.db.scalar(a, @embedFile("packet.sql"), &.{ receipt, source, destination, item });
    _ = try t.db.scalar(a, "INSERT INTO departures(item,destination,packet) VALUES(?,?,?)", &.{ item, destination, packet });
    return packet;
}

const Ref = struct { home: Text, target: i64 };
const Packet = struct {
    version: i64,
    receipt: Text,
    source: Text,
    destination: Text,
    generation: i64,
    work_item: struct { id: i64, title: Text, status: Text, repos: Text, prs: Text, next_step: Text, created: Text, updated: Text },
    links: []const struct { kind: Text, target: Text, added: Text },
    events: []const struct { time: Text, actor: Text, summary: Text, repo: ?Text, branch: ?Text, commit_hash: ?Text },
    dependencies: []const Ref,
    parent: ?Ref = null,
};

pub fn accept(t: work.Tx, path: Text) !Text {
    const a = t.c.a;
    const bytes = try std.Io.Dir.cwd().readFileAlloc(t.c.io, path, a, .unlimited);
    const value = (try std.json.parseFromSlice(std.json.Value, a, bytes, .{})).value;
    const p = (try std.json.parseFromValue(Packet, a, value, .{ .ignore_unknown_fields = true })).value;
    if (value.object.get("version").? != .integer or p.version != 1 or !eq(u8, p.destination, try t.identity())) return error.WrongDestination;
    const receipt = try uuid(a, p.receipt);
    const source = try uuid(a, p.source);
    if (eq(u8, source, p.destination)) return error.SameLedger;
    const digest = try @import("snapshot.zig").payloadDigest(t.c, value, .null);
    const prior = try t.db.scalar(a, "SELECT digest FROM arrivals WHERE receipt=?", &.{receipt});
    if (prior.len != 0) {
        if (!eq(u8, prior, digest)) return error.ReceiptContentChanged;
        return t.db.scalar(a, "SELECT item FROM arrivals WHERE receipt=?", &.{receipt});
    }
    if (value.object.get("generation").? != .integer or p.generation < 0) return error.InvalidGeneration;
    const generation = try std.math.add(i64, p.generation, 1);
    const w = p.work_item;
    for ([_]Text{ w.repos, w.prs }) |list| _ = try std.json.parseFromSlice([]const Text, a, list, .{});
    const item = try t.db.scalar(a, "INSERT INTO work_items(title,status,repos,prs,next_step,created,updated) VALUES(?,?,?,?,?,?,?) RETURNING id", &.{ w.title, w.status, w.repos, w.prs, w.next_step, w.created, w.updated });
    for (p.links) |link| {
        _ = try t.db.scalar(a, "INSERT INTO links(work_item_id,kind,target,added) VALUES(?,?,?,?)", &.{ item, link.kind, link.target, link.added });
    }
    for (p.events) |event| {
        // Keep the imported history while preserving any local commit attribution.
        const row = try std.json.Stringify.valueAlloc(a, event, .{});
        _ = try t.db.scalar(a, "WITH conflict(found) AS (SELECT EXISTS(SELECT 1 FROM events WHERE repo=?1->>'repo' AND commit_hash=?1->>'commit_hash')) " ++
            "INSERT INTO events(time,actor,summary,repo,branch,commit_hash,work_item_id) SELECT ?1->>'time',?1->>'actor'," ++
            "(?1->>'summary') || CASE WHEN found THEN ' [source commit ' || (?1->>'commit_hash') || ']' ELSE '' END," ++
            "?1->>'repo',?1->>'branch',CASE WHEN NOT found THEN ?1->>'commit_hash' END,?2 FROM conflict", &.{ row, item });
    }
    if (p.parent) |parent| {
        _ = try work.execute(t.c, t.db, .@"part-of", .{ .item = try std.fmt.parseInt(i64, item, 10), .target_id = parent.target, .external_home = if (eq(u8, parent.home, p.destination)) "" else parent.home });
    }
    for (p.dependencies) |edge| {
        _ = try t.db.scalar(a, "INSERT INTO edges(item,home,target) VALUES(?,?,?)", &.{ item, if (eq(u8, edge.home, p.destination)) "" else edge.home, try std.fmt.allocPrint(a, "{d}", .{edge.target}) });
    }
    _ = try t.db.scalar(a, "INSERT INTO claims(item,generation) VALUES(?,?)", &.{ item, try std.fmt.allocPrint(a, "{d}", .{generation}) });
    _ = try t.db.scalar(a, "INSERT INTO arrivals(receipt,item,digest) VALUES(?,?,?)", &.{ receipt, item, digest });
    const summary = try std.fmt.allocPrint(a, "Accepted authority from {s}#{d} ({s})", .{ source, w.id, receipt });
    _ = try t.db.scalar(a, "INSERT INTO events(time,actor,summary,work_item_id) VALUES(?,'human',?,?)", &.{ t.at, summary, item });
    return item;
}
