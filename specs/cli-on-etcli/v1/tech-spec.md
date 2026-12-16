# Tech spec: Planar's CLI on etcli

**Shape:** Forma Baseline 0.1.0. **Version:** v1, draft. Cites the
requirements in [prd.md](prd.md). The sources are those of the PRD; code
references are to Planar at `48fafb8`.

## Design sections and requirement citations

| Design ID | Requirement IDs | Design decision | Failure behavior |
|---|---|---|---|
| TS-1 | PRD-R6 | The build, below. | A missing submodule stops `make native` and names `extern/etcli-zig`. A failed Zig build fails the make target with Zig's error. |
| TS-2 | PRD-R1, PRD-R2, PRD-R5 | The command tree, below: 27 leaf commands, each declared from today's rules. | A command line the tree rejects is an etcli parse error: one line on stderr, exit 2. |
| TS-3 | PRD-R2, PRD-R5 | Running, exit codes and messages, below. | A parse error prints etcli's one line and exits 2. A handler error prints `error: planar: <ErrorName>` and exits 1, as today. |
| TS-4 | PRD-R3, PRD-R4 | The context and calling the handlers, below. | A leaf without a line in `runCommand`, or a line that passes another leaf's arguments, fails at compile time. |
| TS-5 | PRD-R2, PRD-R4 | The shared steps, as domain code, below. | Errors from these steps propagate unchanged, so their names and exit codes don't change. |
| TS-6 | PRD-R1, PRD-R2, PRD-R4 | The work verbs keep `work.Args` and `work.execute`; `work.parse` goes, below. | `execute` returns the same errors as today. |
| TS-7 | PRD-R4 | Handler files and domains, below. | — |
| TS-8 | PRD-R2, PRD-R7 | Tests, below. | — |
| TS-9 | PRD-R8 | Documentation, below. | — |
| TS-10 | PRD-R9 | Moving the pin to v0.3.0, below. | If a check fails on v0.3.0, the pin stays and the failure is raised in etcli-zig. |

### TS-1: the build

- **The submodule:** `.gitmodules` adds `extern/etcli-zig`, with URL
  `../etcli-zig.git`, a relative form. It pins the etcli commit of D-4: `4685df9` in
  T-001.
- **The package:** `build.zig.zon` at the root has
  `minimum_zig_version = "0.17.1"` (`.zig-version` stays) and one
  dependency, `.etcli = .{ .path = "extern/etcli-zig" }`.
- **`build.zig`** builds the `planar` executable from `native/main.zig`.
  - It takes `-Dtarget`, `-Doptimize` (the Makefile passes `ReleaseSafe`)
    and `-Dgenerated=<dir>`.
  - It links libc and compiles `<dir>/sqlite3.c` with
    `-DSQLITE_OMIT_LOAD_EXTENSION` at `-O2`, as the Makefile does today.
  - It imports `migration_catalog` from `<dir>/migration_catalog.zig` and
    the `cli` module from the `etcli` dependency.
  - It installs to `zig-out/<TARGET>/planar` through `--prefix`.
  - A `test` step runs the Zig tests of TS-8.
  - Before it adds the dependency, it checks that
    `extern/etcli-zig/build.zig.zon` exists. If not, it fails with
    `extern/etcli-zig is missing: run git submodule update --init`.
- **The Makefile** keeps producing the generated inputs, as today:
  `$(NATIVE_OUT)/sqlite3.c` from `native/vendor/sqlite3.c.gz`, and
  `$(NATIVE_OUT)/migration_catalog.zig` from `ledger/migrations.py`.
  - `native` then runs
    `$(ZIG) build -Dtarget=$(TARGET) -Doptimize=ReleaseSafe -Dgenerated=$(NATIVE_OUT) --prefix $(NATIVE_OUT) --prefix-exe-dir .`,
    so the binary stays at `zig-out/<TARGET>/planar`.
  - `native-test` also runs `$(ZIG) build test` with the same options.
  - `zig-lint` keeps `native` as its scope, so `extern/` is never linted.
- **The workflow:** `.github/workflows/ledger.yml` checks out with
  `submodules: true`. It stays `workflow_dispatch` only.

### TS-2: the command tree

The root is `planar`, with three root flags inherited by every command:
`--directory` (`.path`), `--database` (`.path`) and `--json` (`.bool`,
default `false`). The `leaf` helper of TS-4 adds a flag group `ledger`
(`.required_exactly_one`, `--directory`, `--database`) to every leaf. A
group declared on the root is checked only at the root (SPEC-GROUP-1), so
each leaf needs its own. Each row below declares, as etcli flags and
positionals, a rule that `Options.parse` (`main.zig:38`) or `work.parse`
(`work.zig:42`) enforces today. "int" is `.int`, "list" is `.list = true`,
and "req" is `.required = true`.

| Leaf | Positionals | Flags | Groups and validators |
|---|---|---|---|
| `orient` | — | `--offline` bool, `--events` int default 10 | `--events` validator: 0 to 4294967295 (today `u32`) |
| `list` | — | `--all` bool | — |
| `history` | — | `--item` int, `--unattached` bool, `--search` string | `.mutually_exclusive` `--item`, `--unattached` |
| `export` | — | `--out` path | — |
| `import` | `file` path | — | — |
| `restore` | `file` path | `--previous-home-offline` bool | `.required_exactly_one` with that one flag, so leaving it out exits 2 |
| `migrate up`, `migrate down` | — | — | `migrate` is a group with two leaves |
| `setup-hooks` | — | `--repo` path req, `--dry-run` bool | — |
| `capture-head` | — | — | — |
| `new` | `title` string | `--next` string req, `--status` choice, `--repo` path list, `--pr` string list | — |
| `update` | `item` int | `--title`, `--next` string, `--status` choice, `--repo` path list, `--pr` string list, `--holder` string, `--generation` int | — |
| `link` | `item` int, `target` string | `--kind` choice `adr doc inbox pr other` default `other`, `--holder`, `--generation` | — |
| `event` | `summary` string | `--item` int, `--repo` path, `--branch`, `--commit`, `--actor` string default `human`, `--holder`, `--generation` | — |
| `home`, `dependencies` | `dependencies`: `item` int | — | — |
| `part-of` | `item` int | `--parent` int, `--clear` bool, `--home` string, `--holder`, `--generation` | `.required_exactly_one` `--parent`, `--clear` |
| `blocked-by` | `item` int, `target` int | `--home` string, `--holder`, `--generation` | — |
| `attach` | `item` int, `commit` string | `--repo` path, `--holder`, `--generation` | — |
| `attribute` | `item` int, `commit` string optional | `--repo` path, `--actor` string req, `--next` string, `--holder`, `--generation` | — |
| `record-commit` | — | `--repo` path req, `--commit` string req, `--subject` string default empty, `--branch` string | — |
| `claim` | `item` int | `--holder` string req, `--seconds` int default 900 | — |
| `renew` | `item` int | `--holder` req, `--generation` int req, `--seconds` int default 900, `--note` string | — |
| `release`, `complete` | `item` int | `--holder` req, `--generation` int req, `--note` string | — |
| `transfer` | `item` int | `--to` string req, `--out` path req, `--holder`, `--generation` | — |
| `accept` | `file` path | — | — |

`--status` is a choice of `active`, `blocked` and `done`. The rules that
stay in the handler or domain code, with their errors and exit 1 as today:

- the `--seconds` range (`InvalidLeaseDuration`);
- an empty or blank holder (`EmptyHolder`);
- `update --status done` with a holder (`UseComplete`).

The `migrate` group and each leaf get the `desc` and `doc.examples` that
the hand-written usage text (`main.zig:7`) and [`docs/spec.md`](https://github.com/locusipse/planar/blob/48fafb838ec4573dc56b2e0bfcfaca53ee1c8447/docs/spec.md) §Local work
ledger give them today.

### TS-3: running, exit codes and messages

`run(ctx, argv, stderr)` in `main.zig` returns the exit code, in this
order. The codes match today's (`main.zig:260`).

1. **Version.** A lone `--version` (`argv.len == 2`) prints
   `planar 0.1.0-native.6` and a newline and returns 0, as today
   (`main.zig:166`). It is the one argument check [STD] allows by hand.
2. **Parsing.** `cli.parse(root, argv, &detail)`. A parse error is printed
   with `cli.formatError` (`error: <kind>…`, one line) and returns 2.
3. **Help.** A `.help` result is printed with `cli.writeHelp(root, path,
   ctx.out)` and returns 0. That covers `--help` anywhere, a bare
   `planar`, and a bare `planar migrate`.
4. **A match.** `runCommand(ctx, command)`. Any error it returns prints
   `error: planar: <ErrorName>\n` to stderr and returns 1. Today
   `std.log.err` prints the same text (`main.zig:258`).

`main` sets `umask(0o077)` first, builds the context, calls `run`, flushes
both writers and exits with the code.

### TS-4: the context and calling the handlers

- **`native/context.zig`** defines `Context`, which holds the process
  resources:
  - `io` and the arena allocator: today's `capture.Context`, which the
    context embeds as `ctx.c`, so domain code keeps its signature;
  - the stdout writer;
  - the current directory, resolved once.

  Root flags are not in the context. Every handler reads them from its
  args, as inherited fields: `args.directory`, `args.database`,
  `args.json`.
- **`main`** builds one `Context` on its stack and passes it to `run`, and
  `run` passes it to `runCommand`. There is no file-scope variable.
- **The tree** holds each handler file's `cmd`, passed through
  `leaf(file.cmd)`, which appends the `ledger` group of TS-2. It sets no
  `.run`. `migrate` is a plain group command with the two `migrate.zig`
  leaves.
- **`runCommand(ctx, command)`** switches on `cli.ResultUnion(root)`, with
  one line per leaf (27):
  `.claim => |args| try handlers.claims.lease.claim.run(ctx, args)`. The
  switch is exhaustive, so a leaf without a line doesn't compile, and a
  `run` given another leaf's arguments fails on a missing field. This is
  the pattern of etcli's `examples/organized/main.zig` after etcli-zig#20.
- **The tree is checked at compile time:** `comptime { cli.validate(root); }`.

### TS-5: the shared steps, as domain code

`run()` (`main.zig:161-253`) interleaves steps that several verbs share.
They move, unchanged in order and in their transactions, into
`native/session.zig`, which has no etcli in it:

1. `paths(ctx, directory, database)` resolves the ledger file, its
   directory, `pending/` and whether it is the standard `ledger.db`, using
   `canonical` (`main.zig:155`).
2. `open(ctx, paths, down)` creates the parent directory, then runs
   `openLedger` (`main.zig:135`): `BEGIN IMMEDIATE`, the legacy and version
   checks, and the migrations.
3. `drain(ctx, db, paths, mutation)` calls `capture.drain`.

Rendering moves into `native/output.zig`:

- `workResult(ctx, json, result)` is today's block at `main.zig:219-228`.
- `path(ctx, json, dest)` prints the export path.
- `rows(ctx, json, value)` calls `view.show` or prints JSON.

Each handler calls them in today's order:

| Verbs | Order today, kept |
|---|---|
| Work verbs | Prepare the arguments (`record-commit`: canonical repository and the subject cut at the first line break; `transfer`: the packet-path checks, `main.zig:173-189`). Then `open`, `drain` with mutation true, `work.execute`, `COMMIT`, the packet write for `transfer`, and `workResult`. |
| `import`, `restore` | `open`, `snapshot.load`, `drain` with mutation false, `COMMIT`, and `null` when `--json`. |
| `migrate up`, `migrate down` | `open` with that direction, then `COMMIT`. |
| `orient`, `list`, `history` | `open`, `drain`, the read, `COMMIT`, the search filter, the PR check (`orient` without `--offline`), then `rows`. |
| `export` | `open`, `drain`, the stamp, the destination checks and `writeExport`, then `path`. No `COMMIT`, as today: the transaction ends when the database closes. |
| `setup-hooks`, `capture-head` | Only `paths`. `setup-hooks` refuses a non-standard database (`NonstandardHookDatabase`). Neither opens the ledger. |

### TS-6: the work verbs

- `work.Command`, `work.Args`, `Tx` and `work.execute` stay.
  `work.execute` serialises `Args` to the JSON payload its SQL reads
  (`?1->>'item'`), so the field names must not change.
- Each work handler fills a `work.Args` from its etcli args, field by
  field, with today's defaults (`seconds` 900, `kind` `other`, `actor`
  `human`, `subject` empty). Then it calls `execute` as TS-5 orders.
- `work.parse`, `has` and `number` are deleted (`work.zig:31-138`).

### TS-7: handler files and domains

All under `native/handlers/`; `native/handlers.zig` exposes
`handlers.<domain>.<verb>`:

| Domain | Files | Verbs |
|---|---|---|
| `ledger` | `orient.zig`, `list.zig`, `history.zig`, `export.zig`, `import.zig`, `restore.zig`, `migrate.zig` | 8: `migrate.zig` holds `up` and `down` |
| `hooks` | `setup_hooks.zig`, `capture_head.zig` | 2 |
| `work` | `new.zig`, `update.zig`, `link.zig`, `event.zig`, `home.zig`, `part_of.zig`, `blocked_by.zig`, `dependencies.zig` | 8 |
| `claims` | `lease.zig` | 4: `claim`, `renew`, `release`, `complete` |
| `commits` | `record_commit.zig`, `attach.zig`, `attribute.zig` | 3 |
| `authority` | `transfer.zig`, `accept.zig` | 2 |

A file with several verbs exports one namespace per verb, each with `cmd`
and `run` (`lease.claim.cmd`, `lease.claim.run`). Every file starts with a
`//!` comment (`zig:module-comment`). Command names keep their hyphens; file
names use underscores.

### TS-8: tests

- **Zig.** Each handler file has a `test` that parses every example in its
  `cmd.doc.examples` with `cli.parse` against `root` and checks the
  resulting args. `native/handlers_test.zig` holds the run tests: each makes
  a temporary ledger directory and a test `Context` with stdout into a
  buffer, parses a command line, runs the handler, and checks the buffer
  and the ledger. `build.zig`'s `test` step runs both.
- **Python.** `native/test_cli.py` keeps every existing test and gains the
  contract checks TEST-2 to TEST-6 of [testing-spec.md](testing-spec.md). These go in first, against
  today's binary, and the tree must keep them passing; tests that pin a
  listed difference change with T-004.

### TS-9: documentation

- [`docs/spec.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/spec.md) §Standalone executable: `git submodule update --init`
  before `make native`; the help is generated.
- [`docs/architecture.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/architecture.md): the native layout (`main.zig`, `context.zig`,
  `session.zig`, `output.zig`, `handlers/`) and the build (`build.zig`,
  `extern/etcli-zig`).
- `AGENTS.md`: the layout, the routing rows for `native/handlers/`,
  `extern/` and `specs/`, and the submodule step.
- `README.md`: the source build.

### TS-10: moving the pin to v0.3.0

Once P-3 tags v0.3.0, check out `extern/etcli-zig` at `v0.3.0`, commit the
pointer, and run TEST-12 (T-007).
