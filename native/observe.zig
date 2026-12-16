//! Tracked repositories, the scan of their local Git history, and facts with
//! drift. The scan reads only local Git (no network) and records commits as
//! unclaimed events; facts are stored as the sources state them. No
//! command-line parsing and no printing.
const std = @import("std");
const capture = @import("capture.zig");
const Context = capture.Context;
const Db = @import("sqlite.zig").Db;

/// Merge commits that GitHub makes carry this committer; they are not work. A
/// commit with one parent and this committer (the web editor) is.
const github_committer = "noreply@github.com";
const log_format = "--format=%H%x09%ct%x09%ce%x09%P%x09%s";

const record_commits = @embedFile("record_commits.sql");
const facts_query = @embedFile("facts.sql");

/// What one repository's scan did.
pub const Result = struct {
    clone: []const u8,
    baseline: bool,
    recorded: i64,
    @"error": ?[]const u8,
};

/// Track the clone `path` belongs to; the clone.
pub fn addRepo(c: Context, db: Db, path: []const u8) ![]const u8 {
    const clone = capture.cloneOf(c, path) catch return error.NotARepository;
    _ = try db.scalar(c.a, "INSERT INTO repositories(clone,added) VALUES(?1,strftime('%FT%TZ','now')) ON CONFLICT(clone) DO NOTHING", &.{clone});
    // The baseline is taken here, so no commit made before the first scan is lost.
    if ((try db.scalar(c.a, "SELECT 1 FROM repositories WHERE clone=?1 AND scanned IS NULL", &.{clone})).len > 0) _ = try scanOne(c, db, clone, false);
    return clone;
}

/// Stop tracking the clone `path` belongs to; its recorded commits stay.
pub fn removeRepo(c: Context, db: Db, path: []const u8) ![]const u8 {
    // A clone that is gone is named by the path it was added under.
    const clone = capture.cloneOf(c, path) catch try std.fs.path.resolve(c.a, &.{path});
    _ = try db.scalar(c.a, "DELETE FROM repository_heads WHERE clone=?1", &.{clone});
    if ((try db.scalar(c.a, "DELETE FROM repositories WHERE clone=?1 RETURNING clone", &.{clone})).len == 0) return error.NotTracked;
    return clone;
}

/// The tracked repositories as a JSON document.
pub fn listRepos(c: Context, db: Db) ![]const u8 {
    return db.scalar(c.a, "SELECT json_object('repositories',(SELECT json_group_array(json_object('clone',clone,'added',added,'scanned',scanned) ORDER BY clone) FROM repositories))", &.{});
}

const Head = [2][]const u8;

fn git(c: Context, clone: []const u8, args: []const []const u8) ![]const u8 {
    return c.probe(try std.mem.concat(c.a, []const u8, &.{ &.{ "git", "-C", clone }, args }));
}

/// The local branches of a clone and the commit each points at, by name.
fn branches(c: Context, clone: []const u8) ![]const Head {
    const out = try git(c, clone, &.{ "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads" });
    var heads: std.ArrayList(Head) = .empty;
    var lines = std.mem.tokenizeScalar(u8, out, '\n');
    while (lines.next()) |line| {
        const space = std.mem.indexOfScalar(u8, line, ' ') orelse continue;
        const ref = line[space + 1 ..];
        try heads.append(c.a, .{ if (std.mem.startsWith(u8, ref, "refs/heads/")) ref["refs/heads/".len..] else ref, line[0..space] });
    }
    return heads.items;
}

/// The worktree, by branch, that has each branch checked out.
fn checkouts(c: Context, clone: []const u8) !std.StringHashMapUnmanaged([]const u8) {
    var where: std.StringHashMapUnmanaged([]const u8) = .empty;
    const out = try git(c, clone, &.{ "worktree", "list", "--porcelain" });
    var path: ?[]const u8 = null;
    var lines = std.mem.splitScalar(u8, out, '\n');
    while (lines.next()) |line| {
        if (std.mem.startsWith(u8, line, "worktree ")) {
            path = line["worktree ".len..];
        } else if (std.mem.startsWith(u8, line, "branch refs/heads/")) {
            const real = std.Io.Dir.cwd().realPathFileAlloc(c.io, path orelse continue, c.a) catch continue;
            try where.put(c.a, line["branch refs/heads/".len..], real);
        }
    }
    return where;
}

const Commit = struct { hash: []const u8, time: i64, committer: []const u8, parents: []const []const u8, subject: []const u8 };

/// One `git log` of the commits reachable from `heads` and from none of `seen`.
fn log(c: Context, clone: []const u8, heads: []const []const u8, seen: []const []const u8) ![]const u8 {
    var argv: std.ArrayList([]const u8) = .empty;
    try argv.appendSlice(c.a, &.{ "log", "--topo-order", "--reverse", log_format });
    try argv.appendSlice(c.a, heads);
    for (seen) |sha| try argv.append(c.a, try std.mem.concat(c.a, u8, &.{ "^", sha }));
    try argv.append(c.a, "--");
    return git(c, clone, argv.items);
}

/// Commits reachable from `heads` and from none of `seen`, oldest first, from
/// one Git process. Each has its parents, to attribute it to a branch.
fn newCommits(c: Context, clone: []const u8, heads: []const []const u8, seen: []const []const u8) ![]const Commit {
    const out = log(c, clone, heads, seen) catch retry: {
        // A head the previous scan saw may be gone from the clone.
        var kept: std.ArrayList([]const u8) = .empty;
        for (seen) |sha| {
            _ = git(c, clone, &.{ "rev-parse", "--verify", "--quiet", try std.mem.concat(c.a, u8, &.{ sha, "^{commit}" }) }) catch continue;
            try kept.append(c.a, sha);
        }
        break :retry try log(c, clone, heads, kept.items);
    };
    var commits: std.ArrayList(Commit) = .empty;
    var lines = std.mem.tokenizeScalar(u8, out, '\n');
    while (lines.next()) |line| {
        var fields = std.mem.splitScalar(u8, line, '\t');
        const hash = fields.next() orelse continue;
        const stamp = fields.next() orelse continue;
        const committer = fields.next() orelse continue;
        const parents = fields.next() orelse continue;
        var list: std.ArrayList([]const u8) = .empty;
        var each = std.mem.tokenizeScalar(u8, parents, ' ');
        while (each.next()) |parent| try list.append(c.a, parent);
        try commits.append(c.a, .{ .hash = hash, .time = try std.fmt.parseInt(i64, stamp, 10), .committer = committer, .parents = list.items, .subject = fields.rest() });
    }
    return commits.items;
}

/// What the ledger stores of a scanned commit.
const Row = struct { hash: []const u8, time: i64, subject: []const u8, branch: []const u8, repo: []const u8 };

fn nameBefore(_: void, a: Head, b: Head) bool {
    return std.mem.lessThan(u8, a[0], b[0]);
}

fn indexBefore(_: void, a: usize, b: usize) bool {
    return a < b;
}

/// Each new commit under the first moved branch, in name order, that reaches
/// it, a branch's commits oldest first; the commits GitHub merged are left out.
fn byBranch(c: Context, commits: []const Commit, moved: []const Head, where: std.StringHashMapUnmanaged([]const u8), clone: []const u8, rows: *std.ArrayList(Row)) !void {
    var index: std.StringHashMapUnmanaged(usize) = .empty;
    for (commits, 0..) |commit, i| try index.put(c.a, commit.hash, i);
    const taken = try c.a.alloc(bool, commits.len);
    @memset(taken, false);
    for (moved) |head| {
        var mine: std.ArrayList(usize) = .empty;
        var todo: std.ArrayList(usize) = .empty;
        if (index.get(head[1])) |i| try todo.append(c.a, i);
        while (todo.pop()) |i| {
            if (taken[i]) continue;
            taken[i] = true;
            try mine.append(c.a, i);
            for (commits[i].parents) |parent| if (index.get(parent)) |j| try todo.append(c.a, j);
        }
        std.mem.sort(usize, mine.items, {}, indexBefore);
        for (mine.items) |i| {
            const commit = commits[i];
            if (commit.parents.len > 1 and std.mem.eql(u8, commit.committer, github_committer)) continue;
            try rows.append(c.a, .{ .hash = commit.hash, .time = commit.time, .subject = commit.subject, .branch = head[0], .repo = where.get(head[0]) orelse clone });
        }
    }
}

/// The heads that differ from the previous scan, in `heads` order.
fn movedSince(c: Context, heads: []const Head, previous: []const Head) ![]Head {
    var before: std.StringHashMapUnmanaged([]const u8) = .empty;
    for (previous) |old| try before.put(c.a, old[0], old[1]);
    var moved: std.ArrayList(Head) = .empty;
    for (heads) |head| {
        if (before.get(head[0])) |old| if (std.mem.eql(u8, old, head[1])) continue;
        try moved.append(c.a, head);
    }
    return moved.items;
}

/// Whether a scan after the first found nothing to record.
fn idle(scanned: bool, heads: []const Head, previous: []const Head, moved: []const Head) bool {
    return scanned and moved.len == 0 and heads.len == previous.len;
}

/// What the Git processes of one clone said: the first half of its scan.
const Read = struct {
    heads: []const Head,
    where: std.StringHashMapUnmanaged([]const u8) = .empty,
    commits: []const Commit = &.{},
};

/// Run the Git processes of one clone's scan; it touches no database, so
/// clones can be read at the same time. Its branch heads are read with one
/// Git process; when none moved since the previous scan, that is the only one.
fn readGit(c: Context, clone: []const u8, scanned: bool, previous: []const Head) !Read {
    const heads = try branches(c, clone);
    const moved = try movedSince(c, heads, previous);
    if (idle(scanned, heads, previous, moved)) return .{ .heads = heads };
    var read: Read = .{ .heads = heads, .where = try checkouts(c, clone) };
    if (scanned and moved.len > 0) {
        var unique: std.StringArrayHashMapUnmanaged(void) = .empty;
        for (previous) |old| try unique.put(c.a, old[1], {});
        var tips: std.StringArrayHashMapUnmanaged(void) = .empty;
        for (moved) |head| try tips.put(c.a, head[1], {});
        read.commits = try newCommits(c, clone, tips.keys(), unique.keys());
    }
    return read;
}

/// The heads the previous scan saw in `clone`.
fn previousHeads(c: Context, db: Db, clone: []const u8) ![]const Head {
    const saved = try db.scalar(c.a, "SELECT json_group_array(json_array(branch,head)) FROM repository_heads WHERE clone=?1", &.{clone});
    return (try std.json.parseFromSlice([]const Head, c.a, saved, .{})).value;
}

/// Record what `read` found in `clone`: the second half of its scan, which
/// only the thread that owns the database runs.
fn applyRead(c: Context, db: Db, clone: []const u8, scanned: bool, previous: []const Head, read: Read) !Result {
    const heads = read.heads;
    const moved = try movedSince(c, heads, previous);
    if (idle(scanned, heads, previous, moved)) {
        _ = try db.scalar(c.a, "UPDATE repositories SET scanned=strftime('%FT%TZ','now') WHERE clone=?1", &.{clone});
        return .{ .clone = clone, .baseline = false, .recorded = 0, .@"error" = null };
    }
    var rows: std.ArrayList(Row) = .empty;
    const where = read.where;
    // Know each worktree's clone while it exists, for commits recorded after it is gone.
    var trees = where.valueIterator();
    while (trees.next()) |path| _ = try db.scalar(c.a, "INSERT INTO clones(path,clone) VALUES(?1,?2) ON CONFLICT(path) DO UPDATE SET clone=excluded.clone", &.{ path.*, clone });
    if (scanned and moved.len > 0) {
        std.mem.sort(Head, moved, {}, nameBefore);
        try byBranch(c, read.commits, moved, where, clone, &rows);
    }
    var recorded: i64 = 0;
    if (rows.items.len > 0) {
        const payload = try std.json.Stringify.valueAlloc(c.a, rows.items, .{});
        _ = try db.scalar(c.a, record_commits, &.{ payload, clone });
        recorded = try std.fmt.parseInt(i64, try db.scalar(c.a, "SELECT changes()", &.{}), 10);
        _ = try db.scalar(c.a, "INSERT INTO clones(path,clone) SELECT DISTINCT j.value->>'repo',?2 FROM json_each(?1) AS j WHERE true ON CONFLICT(path) DO UPDATE SET clone=excluded.clone", &.{ payload, clone });
    }
    _ = try db.scalar(c.a, "DELETE FROM repository_heads WHERE clone=?1", &.{clone});
    _ = try db.scalar(c.a, "INSERT INTO repository_heads(clone,branch,head) SELECT ?1,j.value->>0,j.value->>1 FROM json_each(?2) AS j", &.{ clone, try std.json.Stringify.valueAlloc(c.a, heads, .{}) });
    _ = try db.scalar(c.a, "UPDATE repositories SET scanned=strftime('%FT%TZ','now') WHERE clone=?1", &.{clone});
    return .{ .clone = clone, .baseline = !scanned, .recorded = recorded, .@"error" = null };
}

/// Scan one clone.
fn scanOne(c: Context, db: Db, clone: []const u8, scanned: bool) !Result {
    const previous = try previousHeads(c, db, clone);
    return applyRead(c, db, clone, scanned, previous, try readGit(c, clone, scanned, previous));
}

/// The most Git processes a scan runs at once: one per clone being read.
const max_parallel = 8;

/// One clone of a scan, and what reading it gave.
const Job = struct {
    clone: []const u8,
    scanned: bool,
    /// An error here is this clone's alone, as any other of its scan.
    previous: anyerror![]const Head,
    read: anyerror!Read = error.NotRead,
};

/// Record what reading `job` found, or the error that stopped it.
fn applyJob(c: Context, db: Db, job: Job) !Result {
    return applyRead(c, db, job.clone, job.scanned, try job.previous, try job.read);
}

/// Read jobs from `next` on until none is left.
fn work(c: Context, jobs: []Job, next: *std.atomic.Value(usize)) void {
    while (true) {
        const i = next.fetchAdd(1, .monotonic);
        if (i >= jobs.len) return;
        const job = &jobs[i];
        const previous = job.previous catch |err| {
            job.read = err;
            continue;
        };
        job.read = readGit(c, job.clone, job.scanned, previous);
    }
}

/// Read every job, `max_parallel` at a time. Each thread writes only the jobs
/// it takes, and none opens the database. The threads share `c.a`: `main`'s
/// arena, which is thread-safe because its backing `page_allocator` is.
fn readAll(c: Context, jobs: []Job) void {
    var next = std.atomic.Value(usize).init(0);
    var threads: [max_parallel - 1]std.Thread = undefined;
    var started: usize = 0;
    while (started + 1 < @min(max_parallel, jobs.len)) : (started += 1) {
        // Without a thread to spare, the ones running take the rest.
        threads[started] = std.Thread.spawn(.{}, work, .{ c, jobs, &next }) catch break;
    }
    work(c, jobs, &next);
    for (threads[0..started]) |thread| thread.join();
}

const Tracked = struct { clone: []const u8, scanned: ?[]const u8 };

/// The clone `path` names: a tracked clone's own path needs no Git process.
fn trackedClone(c: Context, tracked: []const Tracked, path: []const u8) ![]const u8 {
    const resolved = try std.fs.path.resolve(c.a, &.{path});
    for (tracked) |repo| if (std.mem.eql(u8, repo.clone, resolved)) return resolved;
    return capture.cloneOf(c, path) catch path;
}

/// Scan every tracked repository, or the clone of `only`. A repository that
/// cannot be read is reported and does not stop the rest.
pub fn scan(c: Context, db: Db, only: ?[]const u8) ![]const Result {
    const listed = try db.scalar(c.a, "SELECT json_group_array(json_object('clone',clone,'scanned',scanned) ORDER BY clone) FROM repositories", &.{});
    const tracked = (try std.json.parseFromSlice([]const Tracked, c.a, listed, .{})).value;
    const wanted: ?[]const u8 = if (only) |path| try trackedClone(c, tracked, path) else null;
    var jobs: std.ArrayList(Job) = .empty;
    for (tracked) |repo| {
        if (wanted) |clone| if (!std.mem.eql(u8, clone, repo.clone)) continue;
        try jobs.append(c.a, .{ .clone = repo.clone, .scanned = repo.scanned != null, .previous = previousHeads(c, db, repo.clone) });
    }
    if (jobs.items.len == 0 and only != null) return error.NotTracked;
    // The Git processes run in parallel; the database is written one clone at a time.
    readAll(c, jobs.items);
    var results: std.ArrayList(Result) = .empty;
    for (jobs.items) |job| {
        // A savepoint keeps a failed scan from leaving half of itself.
        try db.exec("SAVEPOINT scan");
        const applied = applyJob(c, db, job);
        if (applied) |result| {
            try db.exec("RELEASE scan");
            try results.append(c.a, result);
        } else |err| {
            try db.exec("ROLLBACK TO scan; RELEASE scan");
            try results.append(c.a, .{ .clone = job.clone, .baseline = false, .recorded = 0, .@"error" = @errorName(err) });
        }
    }
    return results.items;
}

/// The result of `sync` as a JSON document.
pub fn syncDocument(c: Context, results: []const Result) ![]const u8 {
    var total: i64 = 0;
    for (results) |r| total += r.recorded;
    return std.json.Stringify.valueAlloc(c.a, .{ .repositories = results, .recorded = total }, .{});
}

/// Record what `source` says of `key`. A value that does not change keeps the
/// time it was set.
pub fn setFact(c: Context, db: Db, key: []const u8, value: []const u8, source: []const u8, observed: bool) !void {
    if (std.mem.trim(u8, key, " \t\r\n").len == 0 or std.mem.trim(u8, source, " \t\r\n").len == 0) return error.EmptyFactName;
    _ = try db.scalar(c.a,
        \\INSERT INTO facts("key",source,value,observed,set_at) VALUES(?1,?2,?3,?4,strftime('%FT%TZ','now'))
        \\ON CONFLICT("key",source) DO UPDATE SET value=excluded.value, observed=excluded.observed,
        \\set_at=CASE WHEN facts.value=excluded.value AND facts.observed=excluded.observed THEN facts.set_at ELSE excluded.set_at END
    , &.{ key, source, value, if (observed) "1" else "0" });
}

pub fn unsetFact(c: Context, db: Db, key: []const u8, source: []const u8) !void {
    if ((try db.scalar(c.a, "DELETE FROM facts WHERE \"key\"=?1 AND source=?2 RETURNING 1", &.{ key, source })).len == 0) return error.NoSuchFact;
}

/// The facts of `key` (all when null) as a JSON array; with `drift_only`,
/// only the keys whose sources do not all give the same value.
pub fn facts(c: Context, db: Db, key: ?[]const u8, drift_only: bool) ![]const u8 {
    const found = try db.scalar(c.a, facts_query, &.{ key orelse "", if (drift_only) "drift" else "" });
    return if (found.len == 0) "[]" else found;
}
