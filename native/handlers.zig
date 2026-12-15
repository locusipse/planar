//! The handler files, one namespace per domain: `main.zig` reaches each as
//! `handlers.<domain>.<verb>`. Also what several handler files share: the
//! `--status` choices, the optional claim flags, and the helper their tests
//! use to parse a documented example against the real tree.
const std = @import("std");
const cli = @import("cli");

pub const ledger = struct {
    pub const orient = @import("handlers/ledger/orient.zig");
    pub const list = @import("handlers/ledger/list.zig");
    pub const history = @import("handlers/ledger/history.zig");
    pub const @"export" = @import("handlers/ledger/export.zig");
    pub const import = @import("handlers/ledger/import.zig");
    pub const restore = @import("handlers/ledger/restore.zig");
    pub const migrate = @import("handlers/ledger/migrate.zig");
};

pub const observe = struct {
    pub const repo = @import("handlers/observe/repo.zig");
    pub const sync = @import("handlers/observe/sync.zig");
    pub const fact = @import("handlers/observe/fact.zig");
    pub const facts = @import("handlers/observe/facts.zig");
};

pub const hooks = struct {
    pub const setup_hooks = @import("handlers/hooks/setup_hooks.zig");
    pub const capture_head = @import("handlers/hooks/capture_head.zig");
};

pub const work = struct {
    pub const new = @import("handlers/work/new.zig");
    pub const update = @import("handlers/work/update.zig");
    pub const link = @import("handlers/work/link.zig");
    pub const event = @import("handlers/work/event.zig");
    pub const home = @import("handlers/work/home.zig");
    pub const part_of = @import("handlers/work/part_of.zig");
    pub const blocked_by = @import("handlers/work/blocked_by.zig");
    pub const dependencies = @import("handlers/work/dependencies.zig");
};

pub const claims = struct {
    pub const lease = @import("handlers/claims/lease.zig");
};

pub const commits = struct {
    pub const record_commit = @import("handlers/commits/record_commit.zig");
    pub const attach = @import("handlers/commits/attach.zig");
    pub const attribute = @import("handlers/commits/attribute.zig");
};

pub const authority = struct {
    pub const transfer = @import("handlers/authority/transfer.zig");
    pub const accept = @import("handlers/authority/accept.zig");
};

/// The values of `--status`.
pub const statuses: []const []const u8 = &.{ "active", "blocked", "done" };

/// The flags a verb that changes a claimed work item takes: the claim's
/// holder and generation, both needed while the item is claimed.
pub const claim_flags = [_]cli.Flag{
    .{ .long = "--holder", .kind = .string, .value_name = "NAME", .desc = "The claim's holder, when the item is claimed" },
    .{ .long = "--generation", .kind = .int, .value_name = "N", .desc = "The claim's generation, when the item is claimed" },
};

const Result = cli.ResultUnion(@import("main.zig").root);

/// Parse example `index` of `cmd` against the real tree, as the shell would
/// split it (no quoting), and return the args of the leaf `tag`.
pub fn parseExample(comptime cmd: cli.Cmd, comptime index: usize, comptime tag: std.meta.Tag(Result)) !@FieldType(Result, @tagName(tag)) {
    // SAFETY: only words[0..n] is read, and each was written first.
    var words: [32][]const u8 = undefined;
    var n: usize = 0;
    var it = std.mem.tokenizeScalar(u8, cmd.doc.examples[index].command, ' ');
    while (it.next()) |word| : (n += 1) words[n] = word;
    // SAFETY: parse fills detail before it returns an error.
    var detail: cli.Detail = undefined;
    return switch (try cli.parse(@import("main.zig").root, words[0..n], &detail)) {
        .match => |command| @field(command, @tagName(tag)),
        .help => error.HelpNotExpected,
    };
}

test {
    inline for (.{ ledger, observe, hooks, work, claims, commits, authority }) |domain| std.testing.refAllDecls(domain);
}
