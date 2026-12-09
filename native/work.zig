//! The work commands: their names, argument parsing, and the transaction that
//! runs each against the ledger. It does not print results or open the
//! database.
const std = @import("std");
const Context = @import("capture.zig").Context;
const Db = @import("sqlite.zig").Db;
pub const uuid_sql = "lower(hex(randomblob(4))||'-'||hex(randomblob(2))||'-4'||substr(hex(randomblob(2)),2)||'-'||substr('89ab',1+(random() & 3),1)||substr(hex(randomblob(2)),2)||'-'||hex(randomblob(6)))";
pub const Command = enum { transfer, accept, new, update, link, event, claim, renew, release, complete, home, @"part-of", @"blocked-by", dependencies, attach, attribute, @"record-commit" };
pub const Args = struct {
    to: ?[]const u8 = null,
    out: ?[]const u8 = null,
    target_id: ?i64 = null,
    external_home: []const u8 = "",
    clear: bool = false,
    subject: []const u8 = "",
    item: ?i64 = null,
    title: ?[]const u8 = null,
    next: ?[]const u8 = null,
    status: ?[]const u8 = null,
    holder: ?[]const u8 = null,
    generation: ?i64 = null,
    seconds: i64 = 900,
    note: ?[]const u8 = null,
    repos: []const []const u8 = &.{},
    prs: []const []const u8 = &.{},
    target: ?[]const u8 = null,
    kind: []const u8 = "other",
    summary: ?[]const u8 = null,
    actor: []const u8 = "human",
    repo: ?[]const u8 = null,
    branch: ?[]const u8 = null,
    commit: ?[]const u8 = null,
};
fn has(words: []const u8, field: []const u8) bool {
    var it = std.mem.tokenizeScalar(u8, words, ' ');
    while (it.next()) |word| if (std.mem.eql(u8, word, field)) return true;
    return false;
}
fn number(s: []const u8) !i64 {
    return std.fmt.parseInt(i64, s, 10) catch error.Usage;
}
pub fn parse(a: std.mem.Allocator, cmd: Command, argv: []const [:0]const u8) !Args {
    const options = switch (cmd) {
        .transfer => "to out holder generation",
        .accept => "",
        .new => "next status repo pr",
        .update => "title next status repo pr holder generation",
        .link => "kind holder generation",
        .event => "item repo branch commit actor holder generation",
        .claim => "holder seconds",
        .renew => "holder seconds generation note",
        .release, .complete => "holder generation note",
        .home, .dependencies => "",
        .@"part-of" => "parent clear home holder generation",
        .@"blocked-by" => "home holder generation",
        .attribute => "repo actor next holder generation",
        .attach => "repo holder generation",
        .@"record-commit" => "repo commit subject branch",
    };
    var result: Args = .{};
    var repos: std.ArrayList([]const u8) = .empty;
    var prs: std.ArrayList([]const u8) = .empty;
    var positions: std.ArrayList([]const u8) = .empty;
    var actor_given = false;
    var literal = false;
    var i: usize = 0;
    while (i < argv.len) : (i += 1) {
        const arg = argv[i];
        if (!literal and std.mem.eql(u8, arg, "--")) {
            literal = true;
            continue;
        }
        if (literal or !std.mem.startsWith(u8, arg, "--")) {
            try positions.append(a, arg);
            continue;
        }
        const key = arg[2..];
        if (!has(options, key)) return error.Usage;
        if (std.mem.eql(u8, key, "clear")) {
            result.clear = true;
            continue;
        }
        if (i + 1 >= argv.len or std.mem.startsWith(u8, argv[i + 1], "--")) return error.Usage;
        i += 1;
        const val = argv[i];
        if (std.mem.eql(u8, key, "actor")) actor_given = true;
        if (std.mem.eql(u8, key, "repo")) {
            if (cmd == .new or cmd == .update) try repos.append(a, val) else result.repo = val;
        } else if (std.mem.eql(u8, key, "pr")) {
            try prs.append(a, val);
        } else if (std.mem.eql(u8, key, "home")) {
            result.external_home = val;
        } else if (std.mem.eql(u8, key, "parent")) {
            result.target_id = try number(val);
        } else if (std.mem.eql(u8, key, "item")) {
            result.item = try number(val);
        } else if (std.mem.eql(u8, key, "seconds")) {
            result.seconds = try number(val);
        } else if (std.mem.eql(u8, key, "generation")) {
            result.generation = try number(val);
        } else {
            inline for (.{ "to", "out", "title", "next", "status", "kind", "actor", "holder", "note", "commit", "branch", "subject" }) |name| {
                if (std.mem.eql(u8, key, name)) @field(result, name) = val;
            }
        }
    }
    const count = positions.items.len;
    const valid_count = switch (cmd) {
        .home, .@"record-commit" => count == 0,
        .link, .@"blocked-by", .attach => count == 2,
        .attribute => count == 1 or count == 2,
        else => count == 1,
    };
    if (!valid_count) return error.Usage;
    if (cmd == .attribute and !actor_given) return error.Usage;
    if (cmd == .@"record-commit" and (result.repo == null or result.commit == null)) return error.Usage;
    if (cmd == .@"part-of" and result.clear == (result.target_id != null)) return error.Usage;
    if (cmd == .@"blocked-by") result.target_id = try number(positions.items[1]);
    if ((cmd == .attribute or cmd == .attach) and count == 2) result.commit = positions.items[1];
    switch (cmd) {
        .new => {
            result.title = positions.items[0];
            if (result.next == null) return error.Usage;
        },
        .accept => result.target = positions.items[0],
        .event => result.summary = positions.items[0],
        .home, .@"record-commit" => {},
        else => result.item = try number(positions.items[0]),
    }
    if (cmd == .transfer and (result.out == null or result.to == null)) return error.Usage;
    if (cmd == .link) result.target = positions.items[1];
    if (result.status) |status| if (!has("active blocked done", status)) return error.Usage;
    if (!has("adr doc inbox pr other", result.kind)) return error.Usage;
    switch (cmd) {
        .claim, .renew, .release, .complete => {
            if (result.holder == null or (cmd != .claim and result.generation == null)) return error.Usage;
            if (std.mem.trim(u8, result.holder.?, " \t\r\n").len == 0) return error.EmptyHolder;
            if (result.seconds < 1 or result.seconds > 31536000) return error.InvalidLeaseDuration;
        },
        else => {},
    }
    result.repos = repos.items;
    result.prs = prs.items;
    return result;
}

pub const Tx = struct {
    c: Context,
    db: Db,
    payload: []const u8,
    at: []const u8,
    fn query(t: Tx, sql: [:0]const u8) ![]const u8 {
        return t.db.scalar(t.c.a, sql, &.{t.payload});
    }
    fn timed(t: Tx, sql: [:0]const u8) ![]const u8 {
        return t.db.scalar(t.c.a, sql, &.{ t.payload, t.at });
    }
    pub fn guard(t: Tx) !void {
        const ok = try t.timed("WITH live AS (SELECT holder,generation FROM claims WHERE item=?1->>'item' AND holder IS NOT NULL AND expires>?2) " ++
            "SELECT CASE WHEN EXISTS(SELECT 1 FROM live) THEN EXISTS(SELECT 1 FROM live WHERE holder=?1->>'holder' AND generation=?1->>'generation') ELSE (?1->>'holder' IS NULL AND ?1->>'generation' IS NULL) END");
        if (!std.mem.eql(u8, ok, "1")) return error.ClaimMismatch;
    }
    pub fn identity(t: Tx) ![]const u8 {
        try t.db.exec("INSERT OR IGNORE INTO settings(key,value) VALUES('home'," ++ uuid_sql ++ ")");
        return t.db.scalar(t.c.a, "SELECT value FROM settings WHERE key='home'", &.{});
    }
    fn lease(t: Tx, cmd: Command) ![]const u8 {
        _ = try t.identity();
        if (cmd == .claim) {
            if ((try t.timed("SELECT 1 WHERE EXISTS(SELECT 1 FROM work_items WHERE id=?1->>'item' AND status='done') OR EXISTS(SELECT 1 FROM claims WHERE item=?1->>'item' AND holder IS NOT NULL AND expires>?2)")).len > 0) return error.AlreadyHeldOrCompleted;
        } else try t.guard();
        const step = @tagName(cmd);
        const result = try t.db.scalar(t.c.a, "INSERT INTO claims(item,generation,holder,expires) VALUES(?1->>'item',1,?1->>'holder',strftime('%FT%TZ',?2,printf('+%d seconds',?1->>'seconds'))) " ++
            "ON CONFLICT(item) DO UPDATE SET generation=claims.generation+(?3='claim'), holder=CASE WHEN ?3 IN ('claim','renew') THEN excluded.holder END, expires=CASE WHEN ?3 IN ('claim','renew') THEN excluded.expires END " ++
            "RETURNING json_object('item',item,'generation',generation,'holder',holder,'expires',expires)", &.{ t.payload, t.at, step });
        _ = try t.db.scalar(t.c.a, "UPDATE work_items SET updated=?2,next_step=coalesce(nullif(?1->>'note',''),next_step),status=CASE WHEN ?3='complete' THEN 'done' ELSE status END WHERE id=?1->>'item'", &.{ t.payload, t.at, step });
        _ = try t.db.scalar(t.c.a, "INSERT INTO events(time,actor,summary,work_item_id) SELECT ?2,?1->>'holder',printf('%s generation %d',?3,generation)||coalesce(': '||nullif(?1->>'note',''),''),item FROM claims WHERE item=?1->>'item'", &.{ t.payload, t.at, step });
        return result;
    }
    fn mergeRefs(t: Tx, id: []const u8, comptime col: []const u8, values: []const []const u8) ![]const u8 {
        const old = try t.db.scalar(t.c.a, "SELECT " ++ col ++ " FROM work_items WHERE id=?1", &.{id});
        const initial = (try std.json.parseFromSlice([]const []const u8, t.c.a, old, .{})).value;
        var unique = std.StringArrayHashMapUnmanaged(void).empty;
        for (initial) |v| try unique.put(t.c.a, v, {});
        for (values) |v| try unique.put(t.c.a, v, {});
        var encoded: std.ArrayList([]const u8) = .empty;
        for (unique.keys()) |v| try encoded.append(t.c.a, try std.json.Stringify.valueAlloc(t.c.a, v, .{ .escape_unicode = true }));
        return std.fmt.allocPrint(t.c.a, "[{s}]", .{try std.mem.join(t.c.a, ", ", encoded.items)});
    }
    fn dependencies(t: Tx) ![]const u8 {
        return t.query("WITH RECURSIVE deps(home,target) AS (SELECT home,target FROM edges WHERE item=?1->>'item' UNION SELECT e.home,e.target FROM edges e JOIN deps d ON d.home='' AND d.target=e.item) " ++
            "SELECT json_group_array(json_object('home',home,'target',target) ORDER BY home,target) FROM deps");
    }
    fn graph(t: Tx, cmd: Command, args: Args) ![]const u8 {
        if (args.clear) {
            _ = try t.query("DELETE FROM parents WHERE item=?1->>'item'");
            return "null";
        }
        if (args.external_home.len == 0) {
            if ((try t.query("SELECT id FROM work_items WHERE id=?1->>'target_id'")).len == 0) return error.UnknownTarget;
            const edge = if (cmd == .@"part-of") "parents" else "edges";
            const sql = try std.fmt.allocPrintSentinel(t.c.a, "WITH RECURSIVE ancestors(id) AS (SELECT ?1->>'target_id' UNION SELECT e.target FROM {s} e JOIN ancestors a ON e.item=a.id WHERE e.home='') SELECT 1 FROM ancestors WHERE id=?1->>'item'", .{edge}, 0);
            if ((try t.query(sql)).len != 0) return error.Cycle;
        }
        if (cmd == .@"part-of") {
            _ = try t.query("INSERT INTO parents VALUES(?1->>'item',?1->>'external_home',?1->>'target_id') ON CONFLICT(item) DO UPDATE SET target=excluded.target,home=excluded.home");
            return "null";
        }
        _ = try t.query("INSERT INTO edges VALUES(?1->>'item',?1->>'external_home',?1->>'target_id') ON CONFLICT(item,home,target) DO NOTHING");
        return t.dependencies();
    }
    fn attribute(t: Tx, cmd: Command, args: Args) ![]const u8 {
        const repo = try t.c.child(&.{ "git", "-C", args.repo orelse ".", "rev-parse", "--show-toplevel" });
        const event_id = if (args.commit) |ref| blk: {
            const sha = try t.c.child(&.{ "git", "-C", repo, "rev-parse", "--verify", "--end-of-options", try std.mem.concat(t.c.a, u8, &.{ ref, "^{commit}" }) });
            break :blk try t.db.scalar(t.c.a, "SELECT id FROM events WHERE repo=?1 AND commit_hash=?2", &.{ repo, sha });
        } else try t.db.scalar(t.c.a, "SELECT id FROM events WHERE repo=?1 AND actor='unclaimed' AND commit_hash IS NOT NULL ORDER BY time DESC,id DESC LIMIT 1", &.{repo});
        if (event_id.len == 0) return error.UnknownCommit;
        const prior = try t.db.scalar(t.c.a, "SELECT work_item_id FROM events WHERE id=?2 AND work_item_id!=?1->>'item'", &.{ t.payload, event_id });
        if (prior.len > 0) {
            const denied = try t.db.scalar(t.c.a, "SELECT 1 WHERE EXISTS(SELECT 1 FROM departures WHERE item=?1) OR EXISTS(SELECT 1 FROM claims WHERE item=?1 AND holder IS NOT NULL AND expires>?2)", &.{ prior, t.at });
            if (denied.len > 0) return error.PreviousItemUnavailable;
        }
        var update = args;
        update.repos = &.{repo};
        _ = try t.change(.update, update);
        return t.db.scalar(t.c.a, "UPDATE events SET work_item_id=?1->>'item',actor=CASE WHEN ?3='attribute' THEN coalesce(nullif(?1->>'actor',''),actor) ELSE actor END WHERE id=?2 RETURNING json_quote(commit_hash)", &.{ t.payload, event_id, @tagName(cmd) });
    }
    fn change(t: Tx, cmd: Command, args: Args) ![]const u8 {
        const id = if (cmd == .new) try t.timed("INSERT INTO work_items(title,status,next_step,repos,prs,created,updated) VALUES(?1->>'title',coalesce(?1->>'status','active'),?1->>'next','[]','[]',?2,?2) RETURNING id") else try std.fmt.allocPrint(t.c.a, "{d}", .{args.item.?});
        const repos = try t.mergeRefs(id, "repos", args.repos);
        const prs = try t.mergeRefs(id, "prs", args.prs);
        _ = try t.db.scalar(t.c.a, "UPDATE work_items SET title=coalesce(?1->>'title',title),status=coalesce(?1->>'status',status),next_step=coalesce(?1->>'next',next_step),updated=?2,repos=?4,prs=?5 WHERE id=?3", &.{ t.payload, t.at, id, repos, prs });
        for (args.prs) |pr| _ = try t.db.scalar(t.c.a, "INSERT INTO links(work_item_id,kind,target,added) VALUES(?1,'pr',?2,?3) ON CONFLICT(work_item_id,target) DO NOTHING", &.{ id, pr, t.at });
        return id;
    }
};

pub fn execute(c: Context, db: Db, cmd: Command, args: Args) anyerror![]const u8 {
    const t = Tx{ .c = c, .db = db, .payload = try std.json.Stringify.valueAlloc(c.a, args, .{}), .at = try db.scalar(c.a, "SELECT strftime('%FT%TZ','now')", &.{}) };
    if (args.item != null) {
        if ((try t.query("SELECT id FROM work_items WHERE id=?1->>'item'")).len == 0) return error.UnknownWorkItem;
        if (cmd != .transfer and cmd != .dependencies and (try t.query("SELECT 1 FROM departures WHERE item=?1->>'item'")).len != 0) return error.AuthorityTransferred;
    }
    switch (cmd) {
        .claim, .renew, .release, .complete => return t.lease(cmd),
        .transfer => return @import("transfer.zig").prepare(t, args),
        .accept => return @import("transfer.zig").accept(t, args.target.?),
        .home => return std.json.Stringify.valueAlloc(c.a, try t.identity(), .{}),
        .dependencies => return t.dependencies(),
        .update, .@"part-of", .@"blocked-by", .attach, .attribute, .link, .event => if (args.item != null) try t.guard(),
        .new, .@"record-commit" => {},
    }
    switch (cmd) {
        .@"part-of", .@"blocked-by" => return t.graph(cmd, args),
        .attach, .attribute => return t.attribute(cmd, args),
        .@"record-commit" => {
            _ = try t.timed("INSERT INTO events(time,repo,branch,commit_hash,actor,summary) VALUES(?2,?1->>'repo',NULLIF(?1->>'branch',''),?1->>'commit','unclaimed',?1->>'subject') ON CONFLICT(repo,commit_hash) DO NOTHING");
            return "null";
        },
        .new, .update => {
            if (cmd == .update and args.holder != null and std.mem.eql(u8, args.status orelse "", "done")) return error.UseComplete;
            return t.change(cmd, args);
        },
        .link => {
            _ = try t.timed("INSERT INTO links(work_item_id,kind,target,added) VALUES(?1->>'item',?1->>'kind',?1->>'target',?2) ON CONFLICT(work_item_id,target) DO NOTHING");
            _ = try t.timed("UPDATE work_items SET updated=?2 WHERE id=?1->>'item'");
            return "null";
        },
        .event => return t.timed("INSERT INTO events(time,repo,branch,commit_hash,actor,summary,work_item_id) VALUES(?2,?1->>'repo',?1->>'branch',?1->>'commit',?1->>'actor',?1->>'summary',?1->>'item') RETURNING id"),
        else => unreachable,
    }
}
