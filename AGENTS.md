# AGENTS.md

Guidance for coding agents working in this repository.

## What this repository is

Planar ships a SQLite-backed work ledger in `ledger/`. Its standalone CLI
tracks work across sessions and ledger homes. Run `make ledger-test` after
changing the ledger. The planar plugin in `plugins/planar/` gives Claude Code
and Codex skills over that CLI; run `make plugin-test` after changing it.
Planar drives no spec and no orchestration.

The earlier Planar, a command-line tool backed by SQLite, is archived
read-only at [rdrsss/planar-archive](https://github.com/rdrsss/planar-archive).
Use it as a reference for ideas and past decisions. Do not copy its engine,
binaries, migrations or Lua compile step into this repository.

## Context routing table

Find the area you're touching and read that source of truth first.

| If the work is about… | Read first |
|---|---|
| Standalone executable and toolchain | [Zig standards](https://github.com/locusipse/project-standards/blob/main/zig/README.md). Run `make native-test ledger-test` (including SQLFluff, Zig fmt and ZLint); `make check-zig-latest` checks the release pin online. |
| A verb of the native CLI: its flags, arguments and handler | `native/handlers/<domain>/<verb>.zig`, grouped in [native/handlers.zig](native/handlers.zig) and called from `runCommand` in [native/main.zig](native/main.zig); the [Zig CLI standard](https://github.com/locusipse/project-standards/blob/main/zig/docs/cli.md). Run `make native-test`. |
| The etcli submodule and its pin | `extern/etcli-zig` ([etcli-zig](https://github.com/locusipse/etcli-zig)); the rule for `extern/` in [project-standards dependencies](https://github.com/locusipse/project-standards/blob/main/general/dependencies.md). Never edit it here; move the pin in its own change. |
| Why and how the standalone CLI moved onto etcli-zig (done; etcli pinned at a release tag, now `v0.4.0`) | [specs/cli-on-etcli/v1/](specs/cli-on-etcli/v1/prd.md), a Baseline-shaped spec: requirements, design, layout, checks and tasks. |
| The Go program that is to replace the Zig executable: its storage boundary, the only code with SQL or the SQLite driver | [internal/store](internal/store/store.go); the command tree is [cmd/planar/tree.go](cmd/planar/tree.go). Run `make go-test`; set `PLANAR_ORACLE` to a released `planar` to compare the two ([development guide](docs/guides/development.md#the-go-program)). |
| SQL schema changes | [Migration catalog](migrations/README.md), [shared SQL standard](https://github.com/locusipse/project-standards/blob/main/general/sql-migrations.md). Run `make sqlx-test` for cross-client apply/revert. The historical workspace DDL in `ledger/fixtures/workspace_v1.sql` identifies original v1 databases during native upgrades. |
| Local work ledger, migration and command contracts | Run `python3 -m unittest discover -s ledger`. |
| Ledger authority transfer and packet replay | [Native implementation](native/transfer.zig). Run `make native-test ledger-test`. |
| Commit capture and hook setup (the optional fast path) | [ledger/capture.py](ledger/capture.py), [ledger/hooks/](ledger/hooks/) |
| Tracked repositories, the scan of local Git, facts and drift | Python: [ledger/observe.py](ledger/observe.py); native: [native/observe.zig](native/observe.zig) and `native/handlers/observe/`; the scenarios both CLIs share: [ledger/observe_cases.py](ledger/observe_cases.py). Run `make ledger-test native-test`. |
| Workspace export reader, import, restore and history queries | [Native snapshot loader](native/snapshot.zig), [ledger/snapshot.py](ledger/snapshot.py). Verify with `python3 -m unittest discover -s ledger`. |
| The planar plugin: its skills over the CLI, how a skill finds the ledger, what differs between Claude Code and Codex, its tests | [plugins/planar/README.md](plugins/planar/README.md), [references/cli.md](plugins/planar/references/cli.md), [references/hosts.md](plugins/planar/references/hosts.md), `evals/ledger/`. Run `make plugin-test`. |
| Skills, manifests and the marketplace catalog | `plugins/planar/`, [.claude-plugin/marketplace.json](.claude-plugin/marketplace.json); style in [project-standards/plugins](https://github.com/locusipse/project-standards/tree/main/plugins) |
| Python in `ledger/` and `evals/` | [project-standards/python](https://github.com/locusipse/project-standards/tree/main/python) |
| Git, commits, PRs | [project-standards/general/git.md](https://github.com/locusipse/project-standards/tree/main/general) and [Commits](#commits) below |
| Ledger and plugin development commands; installing the plugin | [docs/guides/development.md](docs/guides/development.md) |
| The original Planar, its archive, and the removed spec and conductor plugins | [docs/history.md](docs/history.md) |
| Release notes; contributing from outside | [CHANGELOG.md](CHANGELOG.md), [CONTRIBUTING.md](CONTRIBUTING.md) |

Register every new top-level doc in this table or from a linked document.

## Repository layout

- `ledger/` contains the standalone CLI, store, the repository scan and facts
  (`observe.py`), Git hook, migration reader and tests.
- `native/` is the Zig executable: `main.zig` (the command tree and running
  it), `handlers/<domain>/` (one file per verb), `context.zig`,
  `session.zig`, `output.zig`, and the domain code, among it the scan and
  facts (`observe.zig`, `handlers/observe/`). `build.zig` and
  `build.zig.zon` build it.
- `extern/etcli-zig` is a git submodule: etcli, the argument parser. Run
  `git submodule update --init` once after cloning, before `make native`.
  `extern/` holds only locusipse repositories, pinned by the submodule; never
  edit them here. SQLite stays vendored in `native/vendor/`.
- `cmd/planar/` and `internal/` are the Go program, with dependencies in
  `vendor/`. It runs every command of the Zig executable; `cmd/planar/` is its
  command line.
  `internal/store/sql/` holds its statements; `migrations/embed.go` embeds the
  migrations for it. `internal/ledger/` is what each command does,
  `internal/view/` how results are printed and `internal/jsontext/` the JSON
  reader and writer. `internal/ledger/` holds copies of `native/casefold.tsv`
  and `native/setup.sh`; a test compares them.
- `specs/` holds Forma specs for changes to this repository.

- `plugins/planar/` is the planar plugin root: skills over the public CLI.
  Keep its manifests, skills and references inside it. Its model-free tests
  are in `evals/ledger/`: run `make plugin-test`.
- `.claude-plugin/marketplace.json` at the repository root is the marketplace
  catalog; its one entry points to `./plugins/planar`.
- Repository guidance, the README, licence and `docs/` stay at the repository
  root. Give additional plugins their own directories under `plugins/` and
  manifest namespaces.

## Working rules

- A skill runs only the public `planar` command line. It never opens the
  database, a launcher or a hook.
- Planar drives no spec and no orchestration: add no spec
  skill, agent, profile or loop to the plugin.
- Product content (why Planar exists, for whom, in what order, positioning)
  does not go in this public repository.
- Skills, comments, test names and docs cite only what a reader of this
  public repository can open: a path in it, one of its pull requests or a
  public standard (project-standards `docs:resolvable-references`). Say any
  other reason in words: Planar's spec, proposals and ADRs are private.
- Keep this repository free of machine-specific paths, credentials and
  personal details.

## Standards

Python follows [project-standards/python](https://github.com/locusipse/project-standards/tree/main/python), and the plugins
[project-standards/plugins](https://github.com/locusipse/project-standards/tree/main/plugins). Both guides were written from this
repository; change the guide when a rule here changes.

## Documentation

The rules are in [project-standards/general/documentation.md](https://github.com/locusipse/project-standards/blob/main/general/documentation.md).
This repository adds:

- Planar's spec, architecture and ADRs moved out of this repository on
  2026-12-10 to a private repository; this repository keeps none of its own.
  A change to how Planar works updates them there, as its own pull request
  with the same change ID.
- Update affected documentation in the same change as behavior, interfaces,
  commands, configuration, or test coverage.
- Write for someone new to the area. Lead with the purpose, define unfamiliar
  terms, and use concrete examples. Use Mermaid when a workflow or ownership
  boundary is easier to follow as a diagram. Link to the relevant source and
  keep examples and diagrams aligned with it.
- Distinguish current behavior, planned work, and historical results.
- Before finishing, check changed links, commands, diagrams, and claims
  against the files they describe. Keep one detailed explanation in `docs/`
  and link to it from the relevant entry points.

## Development commands

Run `make` or `make help` from the repository root or worktree holding the
Makefile. Generic `make install` and `make uninstall` require `HOST=codex` or
`HOST=claude`; explicit host targets are listed in help. Do not mutate user
installations or configuration just to test wrappers. An existing explicit or
standing user authorization for the same scope applies; do not request it again.
The user instruction prevails.

`evals/ledger/` is outside the installed plugin: `make plugin-test` runs it.

## Commits

- Sign off every commit (`git commit -s`).
- Bug fixes: commit a failing test first with a subject starting
  `Red test:`, then the fix ([git rules](https://github.com/locusipse/project-standards/blob/main/general/git.md)).
- Stage explicit paths. Do not use `git add -A` or `git add .`.
- Do not add AI co-author trailers to commit messages.
