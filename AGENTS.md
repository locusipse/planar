# AGENTS.md

Guidance for coding agents working in this repository.

## What this repository is

Planar ships a SQLite-backed work ledger: a command-line program written in Go
that tracks work across sessions and ledger homes. Run `make test` after
changing it. The planar plugin in `plugins/planar/` gives Claude Code and Codex
skills over that CLI; run `make plugin-test` after changing it. Planar drives no
spec and no orchestration.

The earlier Planar, a command-line tool backed by SQLite, is archived
read-only at [rdrsss/planar-archive](https://github.com/rdrsss/planar-archive).
Use it as a reference for ideas and past decisions. Do not copy its engine,
binaries, migrations or Lua compile step into this repository.

## Context routing table

Find the area you're touching and read that source of truth first.

| If the work is about… | Read first |
|---|---|
| Building, testing and the release files; the version (one constant in [cmd/planar/main.go](cmd/planar/main.go)) | [Development guide](docs/guides/development.md). Run `make test`. |
| A command: its flags, arguments and help | [cmd/planar/tree.go](cmd/planar/tree.go), parsed by [etcli-go](https://github.com/locusipse/etcli-go); what each command does is in [internal/ledger](internal/ledger/ledger.go), how results print in [internal/view](internal/view/view.go). Run `make test`. |
| The home directory and the registry of projects (`which`, `project`, `workspace`): the contract other programs use | [docs/guides/registry.md](docs/guides/registry.md), [internal/ledger/registry.go](internal/ledger/registry.go), [cmd/planar/registry.go](cmd/planar/registry.go); pinned by [tests/cli/test_registry.py](tests/cli/test_registry.py). Run `make test`. |
| `planar map`: the terminal screen (the shared browser screen of [etui-go](https://github.com/locusipse/etui-go)), its plain lines, its `--json` document and opening a project in Forma | [cmd/planar/map.go](cmd/planar/map.go), [internal/ledger/map.go](internal/ledger/map.go), [the guide](docs/guides/registry.md#the-map); tests in [tests/cli/test_map.py](tests/cli/test_map.py) and [cmd/planar/map_test.go](cmd/planar/map_test.go). It writes nothing. Run `make test`. |
| `planar config`: what can be set on a machine, `config.toml` of the home and the listing programs read | [docs/guides/settings.md](docs/guides/settings.md), [internal/settings](internal/settings/settings.go), [cmd/planar/config.go](cmd/planar/config.go); pinned by [tests/cli/test_config.py](tests/cli/test_config.py). Run `make test`. |
| `planar explorer`: finding and running the web page's program, `planar-explorer`, and what it is told | [cmd/planar/explorer.go](cmd/planar/explorer.go), [the guide](docs/guides/registry.md#the-web-page); tests in [tests/cli/test_explorer.py](tests/cli/test_explorer.py). Run `make test`. |
| Storage: the only code with SQL or the SQLite driver | [internal/store](internal/store/store.go); its statements are in `internal/store/sql/`. Run `make test sql-lint`. |
| SQL schema changes | [Migration catalog](migrations/README.md), [shared SQL standard](https://github.com/locusipse/project-standards/blob/main/general/sql-migrations.md). Run `make sql-lint test sqlx-test`. |
| Ledger authority transfer and packet replay | [internal/ledger/transfer.go](internal/ledger/transfer.go). Run `make test`. |
| Commit capture and hook setup (the optional fast path) | [internal/ledger/hooks.go](internal/ledger/hooks.go), [setup.sh](internal/ledger/setup.sh), [receipts.go](internal/ledger/receipts.go). Run `make test`. |
| Tracked repositories, the scan of local Git, facts and drift | [internal/ledger/observe.go](internal/ledger/observe.go); its scenarios are in [tests/cli/observe_cases.py](tests/cli/observe_cases.py). Run `make test`. |
| Export, import, restore and history queries | [internal/ledger/snapshot.go](internal/ledger/snapshot.go), [queries.go](internal/ledger/queries.go). Run `make test`. |
| Compatibility with ledgers that released executables wrote | [tests/cli/test_compat.py](tests/cli/test_compat.py) and the fixture in `tests/cli/released/`; set `PLANAR_ORACLE` to a released `planar` to compare the two ([development guide](docs/guides/development.md#tests)). |
| The planar plugin: its skills over the CLI, how a skill finds the ledger, what differs between Claude Code and Codex, its tests | [plugins/planar/README.md](plugins/planar/README.md), [references/cli.md](plugins/planar/references/cli.md), [references/hosts.md](plugins/planar/references/hosts.md), `evals/ledger/`. Run `make plugin-test`. |
| Skills, manifests and the marketplace catalog | `plugins/planar/`, [.claude-plugin/marketplace.json](.claude-plugin/marketplace.json); style in [project-standards/plugins](https://github.com/locusipse/project-standards/tree/main/plugins) |
| Python in `tests/`, `evals/` and `internal/ledger/generate_casefold.py` | [project-standards/python](https://github.com/locusipse/project-standards/tree/main/python) |
| Git, commits, PRs | [project-standards/general/git.md](https://github.com/locusipse/project-standards/tree/main/general) and [Commits](#commits) below |
| Ledger and plugin development commands; installing the plugin | [docs/guides/development.md](docs/guides/development.md) |
| The original Planar, its archive, and the removed spec and conductor plugins | [docs/history.md](docs/history.md) |
| Release notes; contributing from outside | [CHANGELOG.md](CHANGELOG.md), [CONTRIBUTING.md](CONTRIBUTING.md) |

Register every new top-level doc in this table or from a linked document.

## Repository layout

- `cmd/planar/` is the command line. `internal/ledger/` is what each command
  does, `internal/store/` the storage boundary (`internal/store/sql/` holds its
  statements), `internal/view/` how results are printed and `internal/jsontext/`
  the JSON reader and writer. Dependencies are in `vendor/`.
- `internal/ledger/casefold.tsv` is the case-folding table the program embeds;
  `internal/ledger/generate_casefold.py` writes it.
- `migrations/` holds the schema changes; `migrations/embed.go` embeds them.
- `tests/cli/` holds black-box tests of the command line (Python, standard
  library only) and `tests/sqlx.sh` the SQLx check.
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
