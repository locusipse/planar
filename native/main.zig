//! The `planar` executable: the configuration, the command tree assembled
//! from the handler files under `handlers/`, and running it. Parsing is
//! etcli's; each handler file declares one verb's command and runs it.
const std = @import("std");
const cli = @import("cli");
const handlers = @import("handlers.zig");
const Context = @import("context.zig").Context;

// Configuration.

const version = "planar 0.1.0-native.10";

/// Every leaf names its ledger with exactly one of `--directory` and
/// `--database`. A group on the root is not checked for its leaves, so
/// `leaf` adds this one to each.
const ledger_group: cli.FlagGroup = .{ .name = "ledger", .mode = .required_exactly_one, .flags = &.{ "--ledger", "--directory", "--database" } };

fn leaf(comptime cmd: cli.Cmd) cli.Cmd {
    var with = cmd;
    with.flag_groups = &(cmd.flag_groups[0..cmd.flag_groups.len].* ++ [_]cli.FlagGroup{ledger_group});
    return with;
}

// The command tree.

pub const root: cli.Cmd = .{
    .name = "planar",
    .desc = "A work ledger: what is in flight, who holds it, and what happened",
    .flags = &.{
        .{ .long = "--ledger", .kind = .path, .value_name = "PATH", .env = "PLANAR_LEDGER", .desc = "The ledger's directory or database file, whichever PATH is" },
        .{ .long = "--directory", .kind = .path, .value_name = "DIR", .desc = "The ledger's directory, holding ledger.db" },
        .{ .long = "--database", .kind = .path, .value_name = "FILE", .desc = "The ledger's database file" },
        .{ .long = "--json", .kind = .bool, .default = .{ .bool = false }, .desc = "Print results as JSON" },
    },
    .cmds = &.{
        leaf(handlers.ledger.orient.cmd),
        leaf(handlers.ledger.list.cmd),
        leaf(handlers.ledger.history.cmd),
        leaf(handlers.work.new.cmd),
        leaf(handlers.work.update.cmd),
        leaf(handlers.work.link.cmd),
        leaf(handlers.work.event.cmd),
        leaf(handlers.work.home.cmd),
        leaf(handlers.claims.lease.claim.cmd),
        leaf(handlers.claims.lease.renew.cmd),
        leaf(handlers.claims.lease.release.cmd),
        leaf(handlers.claims.lease.complete.cmd),
        leaf(handlers.work.dependencies.cmd),
        leaf(handlers.work.blocked_by.cmd),
        leaf(handlers.work.part_of.cmd),
        leaf(handlers.commits.record_commit.cmd),
        leaf(handlers.commits.attach.cmd),
        leaf(handlers.commits.attribute.cmd),
        leaf(handlers.authority.transfer.cmd),
        leaf(handlers.authority.accept.cmd),
        leaf(handlers.ledger.@"export".cmd),
        .{
            .name = "migrate",
            .desc = "Apply or revert schema migrations",
            .cmds = &.{
                leaf(handlers.ledger.migrate.up.cmd),
                leaf(handlers.ledger.migrate.down.cmd),
            },
        },
        leaf(handlers.ledger.import.cmd),
        leaf(handlers.ledger.restore.cmd),
        .{
            .name = "repo",
            .desc = "Choose the repositories whose commits the ledger scans",
            .cmds = &.{
                leaf(handlers.observe.repo.add.cmd),
                leaf(handlers.observe.repo.remove.cmd),
                leaf(handlers.observe.repo.list.cmd),
            },
        },
        leaf(handlers.observe.sync.cmd),
        .{
            .name = "fact",
            .desc = "Record or remove what a source says about a key",
            .cmds = &.{
                leaf(handlers.observe.fact.set.cmd),
                leaf(handlers.observe.fact.unset.cmd),
            },
        },
        leaf(handlers.observe.facts.cmd),
        leaf(handlers.hooks.setup_hooks.cmd),
        leaf(handlers.hooks.capture_head.cmd),
    },
};

comptime {
    cli.validate(root);
}

/// Call the handler file of the command that matched. The switch is
/// exhaustive: a leaf without a line here does not compile.
pub fn runCommand(ctx: *Context, command: cli.ResultUnion(root)) !void {
    switch (command) {
        .orient => |args| try handlers.ledger.orient.run(ctx, args),
        .list => |args| try handlers.ledger.list.run(ctx, args),
        .history => |args| try handlers.ledger.history.run(ctx, args),
        .new => |args| try handlers.work.new.run(ctx, args),
        .update => |args| try handlers.work.update.run(ctx, args),
        .link => |args| try handlers.work.link.run(ctx, args),
        .event => |args| try handlers.work.event.run(ctx, args),
        .home => |args| try handlers.work.home.run(ctx, args),
        .claim => |args| try handlers.claims.lease.claim.run(ctx, args),
        .renew => |args| try handlers.claims.lease.renew.run(ctx, args),
        .release => |args| try handlers.claims.lease.release.run(ctx, args),
        .complete => |args| try handlers.claims.lease.complete.run(ctx, args),
        .dependencies => |args| try handlers.work.dependencies.run(ctx, args),
        .blocked_by => |args| try handlers.work.blocked_by.run(ctx, args),
        .part_of => |args| try handlers.work.part_of.run(ctx, args),
        .record_commit => |args| try handlers.commits.record_commit.run(ctx, args),
        .attach => |args| try handlers.commits.attach.run(ctx, args),
        .attribute => |args| try handlers.commits.attribute.run(ctx, args),
        .transfer => |args| try handlers.authority.transfer.run(ctx, args),
        .accept => |args| try handlers.authority.accept.run(ctx, args),
        .@"export" => |args| try handlers.ledger.@"export".run(ctx, args),
        .migrate_up => |args| try handlers.ledger.migrate.up.run(ctx, args),
        .migrate_down => |args| try handlers.ledger.migrate.down.run(ctx, args),
        .import => |args| try handlers.ledger.import.run(ctx, args),
        .restore => |args| try handlers.ledger.restore.run(ctx, args),
        .repo_add => |args| try handlers.observe.repo.add.run(ctx, args),
        .repo_remove => |args| try handlers.observe.repo.remove.run(ctx, args),
        .repo_list => |args| try handlers.observe.repo.list.run(ctx, args),
        .sync => |args| try handlers.observe.sync.run(ctx, args),
        .fact_set => |args| try handlers.observe.fact.set.run(ctx, args),
        .fact_unset => |args| try handlers.observe.fact.unset.run(ctx, args),
        .facts => |args| try handlers.observe.facts.run(ctx, args),
        .setup_hooks => |args| try handlers.hooks.setup_hooks.run(ctx, args),
        .capture_head => |args| try handlers.hooks.capture_head.run(ctx, args),
    }
}

// Running it.

/// Parse `argv` and run what it asks for. Returns the exit code: 0 on
/// success, help and version; 2 for an invalid command line; 1 when the
/// handler fails, after `error: planar: <ErrorName>` on stderr.
fn run(ctx: *Context, argv: []const []const u8, stderr: *std.Io.Writer) !u8 {
    if (argv.len == 2 and std.mem.eql(u8, argv[1], "--version")) {
        try ctx.write(version ++ "\n");
        return 0;
    }
    // SAFETY: parse fills detail before it returns an error, and it is read
    // only then.
    var detail: cli.Detail = undefined;
    const result = cli.parse(root, cli.withEnv(root, argv, lookup), &detail) catch {
        try cli.formatError(detail, stderr);
        return 2;
    };
    switch (result) {
        .help => |path| try cli.writeHelp(root, path, ctx.out),
        .match => |command| {
            ctx.ledger = switch (command) {
                inline else => |args| args.ledger,
            };
            runCommand(ctx, command) catch |err| {
                try stderr.print("error: planar: {s}\n", .{@errorName(err)});
                return 1;
            };
        },
    }
    return 0;
}

/// The process environment, for `PLANAR_LEDGER`; unset in unit tests.
var environ: ?*const std.process.Environ.Map = null;

fn lookup(name: []const u8) ?[]const u8 {
    const map = environ orelse return null;
    return map.get(name);
}

extern fn umask(mode: std.posix.mode_t) std.posix.mode_t;

pub fn main(init: std.process.Init) !void {
    _ = umask(0o077);
    const a = init.arena.allocator();
    environ = init.environ_map;
    var stdout_buf: [4096]u8 = undefined;
    var stderr_buf: [1024]u8 = undefined;
    var stdout_writer: std.Io.File.Writer = .initStreaming(.stdout(), init.io, &stdout_buf);
    var stderr_writer: std.Io.File.Writer = .initStreaming(.stderr(), init.io, &stderr_buf);
    const stderr = &stderr_writer.interface;
    const code: u8 = start: {
        const argv = try cli.argv(a, init.minimal.args);
        var ctx = Context.init(init.io, a, &stdout_writer.interface) catch |err| {
            try stderr.print("error: planar: {s}\n", .{@errorName(err)});
            break :start 1;
        };
        break :start try run(&ctx, argv, stderr);
    };
    try stdout_writer.interface.flush();
    try stderr.flush();
    std.process.exit(code);
}

test {
    _ = handlers;
}
