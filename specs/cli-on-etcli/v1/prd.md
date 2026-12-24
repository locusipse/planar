# PRD: Planar's CLI on etcli

> A historical record: the Zig program it describes was replaced by the Go program
> in [cmd/planar](../../../cmd/planar/main.go).

**Shape:** Forma Baseline 0.1.0. **Version:** v1, draft. **Predecessor:** none.

**Sources** (each cited below by its tag):

- **[B1] [B2] [B3]** The refactor-scan briefs of 2026-12-09, written to
  `reports/refactor-2026-12-09-1814/` in the workspace: `spec-C-001.md`
  (rule `zig:cli-etcli`), `spec-C-002.md` (`zig:cli-main`) and
  `spec-C-003.md` (`zig:cli-handlers`). Planar was scanned and rechecked at
  `69ccefe`.
- **[STD]** project-standards
  [`zig/docs/cli.md`](https://github.com/locusipse/project-standards/blob/main/zig/docs/cli.md)
  at `25030bd`, as amended by
  [project-standards#29](https://github.com/locusipse/project-standards/pull/29):
  programs with handler files parse with `cli.parse` and call their
  handlers themselves.
- **[OWN]** The owner's decisions of 2026-12-09, in the workspace session
  that wrote this spec:
  - Planar's Makefile drives a `build.zig` and `build.zig.zon`.
  - etcli-zig enters as a git submodule under `extern/`, because `extern/`
    is reserved for locusipse repositories the organization controls,
    pinned by the submodule. SQLite stays under `vendor/`. This becomes a
    project-standards rule for every repository.
  - The context belongs to Planar, and etcli doesn't carry it. Planar
    parses with `cli.parse` and calls its handlers itself with its own
    context. etcli adds only `cli.writeHelp`, for help on a runtime path
    ([etcli-zig#20](https://github.com/locusipse/etcli-zig/pull/20)). This
    replaces an earlier choice to add context support to etcli
    (etcli-zig#19, closed).
  - Planar pins etcli's `main` until v0.3.0 is tagged after the move,
    then the tag (A-1, accepted). Empty positionals failing with exit 2 is
    accepted (O-1).
  - The handler-file layout in [STD] is confirmed as written.
- **[CODE]** Planar at `48fafb8`: `native/main.zig` (262 lines),
  `native/work.zig` (273 lines), `native/test_cli.py`, `Makefile`,
  `.github/workflows/ledger.yml` and [`docs/spec.md`](https://github.com/locusipse/planar/blob/48fafb838ec4573dc56b2e0bfcfaca53ee1c8447/docs/spec.md) §Local work ledger and
  §Standalone executable.
- **[ETCLI]** etcli-zig at `2365895`: [`docs/spec.md`](https://github.com/locusipse/etcli-zig/blob/2365895e4299a4efca9c1e9169758710eec61e73/docs/spec.md) and its rules
  on a group with an empty tail, `--help`, the order of leaf errors,
  `--version`, flag groups and empty arguments, plus
  `docs/guides/organizing-a-cli.md` and `docs/guides/errors-and-exit-codes.md`.

## Problem and sources

Planar's standalone CLI parses its command line by hand. `Options.parse`
(`native/main.zig:38`) is a 21-branch loop that ties options to verbs with
checks such as `eq(u8, arg, "--all") and eq(u8, o.command, "list")`, and
`work.parse` (`native/work.zig:42`) is a second parser for the 17 work
verbs. A hand-written `usage` string sits at `main.zig:7`, and `run()`
dispatches all 27 leaf commands on `if` chains. This breaks three decided
rules of [STD]: `zig:cli-etcli`, `zig:cli-main` and `zig:cli-handlers`
([B1] [B2] [B3]).

The move must keep Planar's public interface. The workspace launcher,
commit hooks and the Python reference ledger depend on it, and
`native/test_cli.py` checks it against the reference [CODE]. The
etcli-zig v0.3.0 tag waits until this move is done [OWN].

### Decisions

| ID | Decision | Source |
|---|---|---|
| D-1 | etcli-zig is a git submodule at `extern/etcli-zig`, pinned by the submodule commit. SQLite stays vendored under `native/vendor/`. | [OWN] |
| D-2 | A root `build.zig` and `build.zig.zon` build the executable. The Makefile drives them; `make native`, `make native TARGET=…` and `make native-test` keep their names and output paths. | [OWN] |
| D-3 | `main.zig` parses with `cli.parse` and calls each handler file's `run(ctx, args)` through an exhaustive switch, with a context `main` builds. Help is printed with `cli.writeHelp` (P-2) and parse errors with `cli.formatError`. No `cli.run`, no `cli.handler`, no file-scope context variable. | [OWN]; [STD] as amended |
| D-4 | The submodule pins etcli's `main` at `4685df9`, the merge of etcli-zig#20, which adds `cli.writeHelp` (T-001). It moves to `v0.3.0` once Planar's move is done and that is tagged (T-007). v0.2.0 can't be used: it targets Zig 0.16 and uses the `**` operator that Zig 0.17 removed. | [OWN]; see A-1 |
| D-5 | The handler-file layout of [STD] §Handler files is followed as written. | [OWN] |

### Assumptions

- **A-1.** Accepted by the owner on 2026-12-09: Planar pins etcli's
  `main` until v0.3.0 is tagged after the move, an exception to etcli's
  "consumers pin a tag" for that window. v0.2.0, the owner's first choice,
  doesn't build on Zig 0.17, so T-001 pins `4685df9` directly (D-4).
- **A-2.** Withdrawn: it assumed etcli would pass the context (D-3).

### Prerequisites outside this repository

| ID | Prerequisite | Blocks |
|---|---|---|
| P-1 | project-standards: the `extern/` and `vendor/` rule from D-1, as a standard for every repository. | Nothing in the code; T-001 cites it once it exists. |
| P-2 | etcli-zig: `cli.writeHelp(root, path, writer)` ([etcli-zig#20](https://github.com/locusipse/etcli-zig/pull/20)). | T-004 |
| P-3 | etcli-zig: tag v0.3.0, after T-006 merges. | T-007 |

### Decided questions

- **O-1.** Decided by the owner on 2026-12-09: accepted. Under etcli an empty positional is skipped (a known issue of etcli's spec), so
  `planar new "" --next x` and `planar event ""` would fail with exit 2.
  Today they create an item or event with an empty title or summary.
  The change is accepted, since an empty title is not useful, and TEST-6
  pins it.

### Non-goals

No new command, flag or output format. No change to the Python ledger in
`ledger/`, the SQL, the migrations, the receipt format or the hooks'
command lines. No change to which commands the binary accepts, except
where PRD-R2 lists a difference.

## Requirements and acceptance scenarios

| Requirement ID | Observable result | Source | Acceptance scenario |
|---|---|---|---|
| PRD-R1 | `native/` parses its command line only through etcli. It has no hand-written argument loop, `argv` indexing, comparison of arguments, or usage text. | [B1] [STD] §Parse arguments with etcli | S-1 |
| PRD-R2 | Every command line that works today gives the same stdout, the same ledger contents and exit 0. Every command line rejected today is still rejected: exit 2 for a usage error, 1 for any other failure. A handler failure prints `error: planar: <ErrorName>` to stderr, as today. Differences, each pinned by a check: `--help` output is generated; usage errors print etcli's one-line error instead of the usage text; root flags (`--directory`, `--database`, `--json`) are also accepted after a work verb; a bare `planar` or `planar migrate` prints help and exits 0 instead of 2, as etcli does for a group with an empty tail; O-1. | [CODE] `main.zig:255-261`; [OWN] | S-2, S-3, S-4 |
| PRD-R3 | `native/main.zig` holds only the configuration (name, version, umask), the root `cli.Cmd` with `comptime { cli.validate(root); }`, the `leaf` helper, `runCommand` (the switch that calls the handler files), `run` (the `--version` check, `cli.parse`, help, errors and exit codes), and `pub fn main`, which builds the context, calls `run` and exits with its code. | [B2] [STD] §What main.zig holds | S-5 |
| PRD-R4 | Each of the 27 leaf commands lives in a handler file under `native/handlers/<domain>/`. Each file exports `cmd` without `.run` and `run(ctx, args)`; `native/handlers.zig` groups them; an exhaustive switch in `main.zig` calls them. `claim`, `renew`, `release` and `complete` share one file. Handlers are thin and get process resources only through the context, never a global. | [B3] [STD] §Up to three verbs, §Handler files; D-3, D-5 | S-5, S-6 |
| PRD-R5 | `planar --version` prints `planar 0.1.0-native.6` and exits 0. `planar --help`, and `--help` on any command, prints generated help and exits 0. | [CODE] `main.zig:166`; [STD] | S-3 |
| PRD-R6 | The build gets etcli from the `extern/etcli-zig` submodule through `build.zig.zon`. A fresh clone builds after `git submodule update --init`. `make native` writes `zig-out/native/planar`, and `make native TARGET=aarch64-linux-musl` writes `zig-out/aarch64-linux-musl/planar`, each with SQLite inside. The by-hand workflow checks out the submodule. | D-1, D-2; [CODE] `Makefile`, `ledger.yml` | S-7 |
| PRD-R7 | Each handler file is tested in Zig by parsing a real command line with `cli.parse`. Run tests on a temporary ledger cover each domain. Both run under `make native-test`. | [STD] §Handler files, "Test a handler" | S-6 |
| PRD-R8 | The docs describe the new layout and build: [`docs/spec.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/spec.md) §Standalone executable, [`docs/architecture.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/architecture.md), `AGENTS.md` (layout, routing, submodule setup) and the README's development section. | Planar `AGENTS.md` §Documentation | S-8 |
| PRD-R9 | Once etcli v0.3.0 is tagged (P-3), the submodule points at that tag and every check still passes. | D-4 | S-9 |

### S-1: no hand-written parsing (PRD-R1)

- **Given** the branch after T-005.
- **When** the `zig:cli-etcli` *Detect:* search of [STD] runs over `native/`.
- **Then** it lists no file.
- **And** `native/` contains no `usage` constant and no `Options` struct, and `work.zig` has no `parse`.

### S-2: the same results for the same command lines (PRD-R2)

- **Given** a temporary ledger.
- **When** `native/test_cli.py` runs every command line it runs today, against both the new binary and the Python reference ledger.
- **Then** every comparison it makes passes unchanged.
- **And** the exit-code contract of TEST-2 holds:
  - `list --bogus`, `history --item 1 --unattached`, `migrate sideways`, a missing `--directory`, and `restore FILE` without `--previous-home-offline` exit 2;
  - `claim 99 --holder a` on a missing item exits 1, with `error: planar: UnknownWorkItem` on stderr.

### S-3: help and version (PRD-R2, PRD-R5)

- **Given** the built binary.
- **When** it runs `--version`, `--help` and `claim --help`.
- **Then** `--version` prints exactly `planar 0.1.0-native.6` and a newline.
- **And** both help requests exit 0 with generated help naming the command and its flags. `claim --help` lists `--holder` and `--seconds`.

### S-4: root flags anywhere (PRD-R2)

- **Given** a ledger with one item.
- **When** `planar new T --next n --directory D --json` runs.
- **Then** it exits 0 and prints JSON. Today that command line exits 2.
- **And** `planar --directory D --json new T --next n` still works.

### S-5: the layout (PRD-R3, PRD-R4)

- **Given** the branch after T-005.
- **When** the `zig:cli-handlers` *Detect:* search of [STD] runs.
- **Then** it prints `native/main.zig: on etcli, 0 .run in main.zig`.
- **And** review finds:
  - in `main.zig`, only PRD-R3's three parts;
  - 27 leaf commands, all attached from `handlers/`;
  - no file-scope context variable.

### S-6: handler tests (PRD-R4, PRD-R7)

- **Given** `zig build test`.
- **When** it runs.
- **Then** every handler file's parse test passes.
- **And** the run tests do too. Each of these creates a temporary ledger, runs one handler with a test context and checks the ledger and the output. At least one per domain, and `claim` then `renew` with the generation returned.

### S-7: the build (PRD-R6)

- **Given** a fresh clone and `git submodule update --init`.
- **When** `make native` and `make native TARGET=aarch64-linux-musl` run.
- **Then** both binaries exist at the paths in PRD-R6.
- **And** `zig-out/native/planar --version` runs.
- **And** without the submodule checked out, `make native` fails and names the missing `extern/etcli-zig`.

### S-8: the docs (PRD-R8)

- **Given** the branch after T-006.
- **When** a reader follows `AGENTS.md` and [`docs/spec.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/spec.md) §Standalone executable from a fresh clone.
- **Then** the commands they give build and test the binary.
- **And** the routing table names `native/handlers/`, `extern/` and this spec.

### S-9: the pin moves to v0.3.0 (PRD-R9)

- **Given** etcli v0.3.0 tagged.
- **When** the submodule is moved to the tag.
- **Then** `git -C extern/etcli-zig describe --tags --exact-match` prints `v0.3.0`.
- **And** `make native-test` passes.
