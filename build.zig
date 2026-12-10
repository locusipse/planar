//! Build graph of Planar's standalone ledger: the `planar` executable, with
//! SQLite and the generated migration catalog inside it and etcli from the
//! `extern/etcli-zig` submodule, and the `test` step. The Makefile drives it
//! (`make native`, `make native-test`): it generates SQLite's source and the
//! migration catalog into the directory named by `-Dgenerated` first.
const std = @import("std");

pub fn build(b: *std.Build) void {
    const target = b.standardTargetOptions(.{});
    const optimize = b.standardOptimizeOption(.{});
    const generated = b.option(
        []const u8,
        "generated",
        "Directory holding sqlite3.c and migration_catalog.zig (the Makefile sets it)",
    ) orelse {
        std.debug.print("planar: -Dgenerated is required; build with `make native`\n", .{});
        std.process.exit(1);
    };

    // etcli is a submodule (project-standards general/dependencies.md): fail
    // with the fix rather than with a missing-path error from the package.
    std.Io.Dir.cwd().access(b.graph.io, "extern/etcli-zig/build.zig.zon", .{}) catch {
        std.debug.print("planar: extern/etcli-zig is missing: run git submodule update --init\n", .{});
        std.process.exit(1);
    };
    const etcli = b.dependency("etcli", .{ .target = target, .optimize = optimize });

    // SQLite as Planar has always built it: -O2 without loadable extensions.
    const sqlite = b.addLibrary(.{
        .name = "sqlite3",
        .linkage = .static,
        .root_module = b.createModule(.{
            .target = target,
            .optimize = .ReleaseFast,
            .link_libc = true,
        }),
    });
    sqlite.root_module.addCSourceFile(.{
        .file = .{ .cwd_relative = b.pathJoin(&.{ generated, "sqlite3.c" }) },
        .flags = &.{ "-O2", "-DSQLITE_OMIT_LOAD_EXTENSION" },
    });

    const catalog = b.createModule(.{
        .root_source_file = .{ .cwd_relative = b.pathJoin(&.{ generated, "migration_catalog.zig" }) },
    });

    const imports: []const std.Build.Module.Import = &.{
        .{ .name = "migration_catalog", .module = catalog },
        .{ .name = "cli", .module = etcli.module("cli") },
    };
    const planar = b.createModule(.{
        .root_source_file = b.path("native/main.zig"),
        .target = target,
        .optimize = optimize,
        .link_libc = true,
        .imports = imports,
    });
    planar.linkLibrary(sqlite);

    const exe = b.addExecutable(.{ .name = "planar", .root_module = planar });
    b.installArtifact(exe);

    // The test step runs the unit and parse tests under main.zig, then the
    // handler run tests on a temporary ledger.
    const test_step = b.step("test", "Run the native Zig tests");
    const tests = b.addTest(.{ .root_module = planar });
    test_step.dependOn(&b.addRunArtifact(tests).step);
    const runs_module = b.createModule(.{
        .root_source_file = b.path("native/handlers_test.zig"),
        .target = target,
        .optimize = optimize,
        .link_libc = true,
        .imports = imports,
    });
    runs_module.linkLibrary(sqlite);
    const runs = b.addTest(.{ .root_module = runs_module });
    test_step.dependOn(&b.addRunArtifact(runs).step);
}
