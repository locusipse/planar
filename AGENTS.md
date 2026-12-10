# AGENTS.md

Guidance for coding agents working in this repository.

## What this repository is

Planar ships a SQLite-backed work ledger in `ledger/`. Its standalone CLI
tracks work across sessions and ledger homes. Run `make ledger-test` after
changing the ledger. The ledger plugin in `plugins/ledger/` gives Claude Code
and Codex skills over that CLI; run `make plugin-test` after changing it.
The same repository still ships the spec skills for Claude Code and Codex
under the `planar` plugin name and the conductor plugin under
`plugins/conductor/`. Both are deprecated
([ADR 0013](https://github.com/locusipse/products/blob/main/planar/adrs/planar-0013-deprecate-the-spec-and-conductor-plugins.md)):
Planar drives no spec and no orchestration. New specs are written with
[Forma](https://github.com/locusipse/forma), and loops run in Centurion.

The earlier Planar, a command-line tool backed by SQLite, is archived
read-only at [rdrsss/planar-archive](https://github.com/rdrsss/planar-archive).
Use it as a reference for ideas and past decisions. Do not copy its engine,
binaries, migrations or Lua compile step into this repository.

## Context routing table

Find the area you're touching and read that source of truth first.

| If the work is about… | Read first |
|---|---|
| Standalone executable and toolchain | [Native CLI](https://github.com/locusipse/products/blob/main/planar/specs/spec.md#standalone-executable), [Zig standards](https://github.com/locusipse/project-standards/blob/main/zig/README.md). Run `make native-test ledger-test` (including SQLFluff, Zig fmt and ZLint); `make check-zig-latest` checks the release pin online. |
| A verb of the native CLI: its flags, arguments and handler | `native/handlers/<domain>/<verb>.zig`, grouped in [native/handlers.zig](native/handlers.zig) and called from `runCommand` in [native/main.zig](native/main.zig); the [Zig CLI standard](https://github.com/locusipse/project-standards/blob/main/zig/docs/cli.md). Run `make native-test`. |
| The etcli submodule and its pin | `extern/etcli-zig` ([etcli-zig](https://github.com/locusipse/etcli-zig)); the rule for `extern/` in [project-standards dependencies](https://github.com/locusipse/project-standards/blob/main/general/dependencies.md). Never edit it here; move the pin in its own change. |
| Why and how the standalone CLI moved onto etcli-zig (done; etcli pinned at a release tag, now `v0.3.1`) | [specs/cli-on-etcli/v1/](specs/cli-on-etcli/v1/prd.md), a Forma Baseline spec: requirements, design, layout, checks and tasks. |
| SQL schema changes | [Migration catalog](migrations/README.md), [shared SQL standard](https://github.com/locusipse/project-standards/blob/main/general/sql-migrations.md). Run `make sqlx-test` for cross-client apply/revert. The historical workspace DDL in `ledger/fixtures/workspace_v1.sql` identifies original v1 databases during native upgrades. |
| Local work ledger, migration and command contracts | [Local CLI](https://github.com/locusipse/products/blob/main/planar/specs/spec.md#local-work-ledger). Run `python3 -m unittest discover -s ledger`. |
| Ledger authority transfer and packet replay | [Handoff contract](https://github.com/locusipse/products/blob/main/planar/specs/spec.md#moving-authority-between-homes), [native implementation](native/transfer.zig). Run `make native-test ledger-test`. |
| Commit capture and hook setup | [Commit capture](https://github.com/locusipse/products/blob/main/planar/specs/spec.md#commit-capture) |
| Workspace export reader, import, restore and history queries | [Native snapshot loader](native/snapshot.zig), [ledger/snapshot.py](ledger/snapshot.py). Verify with `python3 -m unittest discover -s ledger`. |
| What the deprecated spec plugin does: commands, the method, roles, hosts, status | [planar/specs/spec.md](https://github.com/locusipse/products/blob/main/planar/specs/spec.md) in products |
| How work is done with the deprecated spec plugin: specs, tasks, gates, the loop, stops, amendments, its gap log | [planar/specs/methodology.md](https://github.com/locusipse/products/blob/main/planar/specs/methodology.md) in products (linked from the spec) |
| How the deprecated plugins are put together | [planar/architecture/](https://github.com/locusipse/products/tree/main/planar/architecture) in products |
| Why a build choice was made | [planar/adrs/](https://github.com/locusipse/products/blob/main/planar/adrs/README.md) in products |
| How Planar is tested and verified | [planar/verification/](https://github.com/locusipse/products/tree/main/planar/verification) in products |
| Why Planar exists, for whom, in what order | [Planar PRD](https://github.com/locusipse/products/blob/main/planar/prd.md) |
| Spec shapes, which replace the spec plugin | [Forma PRD](https://github.com/locusipse/products/blob/main/forma/prd.md) |
| The task lifecycle, loop, escalation, amendments, packets | `plugins/planar/references/` ([lifecycle](plugins/planar/references/lifecycle.md), [loop](plugins/planar/references/loop.md), [escalation](plugins/planar/references/escalation.md), [amendments](plugins/planar/references/amendments.md), [packets](plugins/planar/references/packets.md)) |
| What differs between Claude Code and Codex | [plugins/planar/references/hosts.md](plugins/planar/references/hosts.md) |
| The ledger plugin: its skills over the CLI, how a skill finds the ledger, the host contract, its tests | [plugins/ledger/README.md](plugins/ledger/README.md), [references/cli.md](plugins/ledger/references/cli.md), [references/hosts.md](plugins/ledger/references/hosts.md), `evals/ledger/`. Run `make plugin-test`. |
| Skills, agents, manifests and the marketplace catalog | `plugins/ledger/`, `plugins/planar/`, `plugins/conductor/`, [.claude-plugin/marketplace.json](.claude-plugin/marketplace.json); style in [project-standards/plugins](https://github.com/locusipse/project-standards/tree/main/plugins) |
| Evals: the harness, cases, measurements, gates | [docs/evals/README.md](docs/evals/README.md), then [evals/README.md](evals/README.md) |
| Python in `ledger/` and `evals/` | [project-standards/python](https://github.com/locusipse/project-standards/tree/main/python) |
| Formal models (TLA+) of routing, spec gates, task lifecycle | [docs/formal/README.md](docs/formal/README.md) |
| Planar's working spec set, whose IDs the references cite | `~/.planar/projects/planar/`, outside the repository ([spec](https://github.com/locusipse/products/blob/main/planar/specs/spec.md#where-the-working-specs-live)) |
| Git, commits, PRs | [project-standards/general/git.md](https://github.com/locusipse/project-standards/tree/main/general) and [Commits](#commits) below |
| Installing the deprecated plugins; ledger and evaluation development commands | [docs/guides/plugin-installation.md](docs/guides/plugin-installation.md), [docs/guides/development.md](docs/guides/development.md) |
| The original Planar and its archive | [docs/history.md](docs/history.md) |
| Release notes; contributing from outside | [CHANGELOG.md](CHANGELOG.md), [CONTRIBUTING.md](CONTRIBUTING.md) |
| Raising a need, handing off work, or items addressed to this repository | [Planar's inbox](https://github.com/locusipse/products/tree/main/planar/inbox), per [the inbox pattern](https://github.com/locusipse/project-standards/blob/main/general/inbox.md) |

Register every new top-level doc in this table or from a linked document.

## Owning product and inbox

Planar owns this repository ([product map](https://github.com/locusipse/products/blob/main/AGENTS.md#product-map)). To raise a need or hand
off work, add a file to [Planar's inbox](https://github.com/locusipse/products/tree/main/planar/inbox) in the products repository.
Before starting work, check that inbox for items addressed to this
repository. How it works: [the inbox pattern](https://github.com/locusipse/project-standards/blob/main/general/inbox.md).

## Repository layout

- `ledger/` contains the standalone CLI, store, Git hook, migration reader and tests.
- `native/` is the Zig executable: `main.zig` (the command tree and running
  it), `handlers/<domain>/` (one file per verb), `context.zig`,
  `session.zig`, `output.zig`, and the domain code. `build.zig` and
  `build.zig.zon` build it ([architecture](https://github.com/locusipse/products/blob/main/planar/architecture/architecture.md)).
- `extern/etcli-zig` is a git submodule: etcli, the argument parser. Run
  `git submodule update --init` once after cloning, before `make native`.
  `extern/` holds only locusipse repositories, pinned by the submodule; never
  edit them here. SQLite stays vendored in `native/vendor/`.
- `specs/` holds Forma specs for changes to this repository.

- `plugins/planar/` is the installable Planar plugin root. Keep its manifests,
  skills, agents, references, profiles, workflows and examples inside it.
- `.claude-plugin/marketplace.json` at the repository root is the marketplace
  catalog; its entries point to `./plugins/planar`, `./plugins/conductor` and
  `./plugins/ledger`.
- `plugins/ledger/` is the ledger plugin, skills over the public CLI, built in
  change P-55; it takes the name `planar` once the deprecated plugin leaves.
  Its model-free tests are in `evals/ledger/`: run `make plugin-test`.
- Repository guidance, the README, licence and `docs/` stay at the repository
  root. Give additional plugins their own directories under `plugins/` and
  manifest namespaces.

## Working rules

- Keep the spec plugin engine-free. If a task seems to need an engine, a database or a
  compiled format, record the gap and the evidence for it instead of building
  one ([ADR 0001](https://github.com/locusipse/products/blob/main/planar/adrs/planar-0001-no-engine-markdown-is-the-source-of-truth.md)).
- The `planar` and `conductor` plugins are deprecated
  ([ADR 0013](https://github.com/locusipse/products/blob/main/planar/adrs/planar-0013-deprecate-the-spec-and-conductor-plugins.md)).
  Add no skill, agent, profile, loop or feature to either; fix one only when
  a project already under way needs it. Don't start a new project or run
  with them: new specs are written with Forma, and loops run in Centurion.
- Product content (why Planar exists, for whom, in what order, positioning)
  does not go in this public repository; it lives in the products repository.
- Markdown specs are the source of truth. Skills and agents should cite the
  spec sections they implement.
- The plugin keeps each project's specs and task records under
  `~/.planar/projects/<project>/`. This repository's own specs are at
  `~/.planar/projects/planar/`. Work only inside the project directory you
  were given, and never delete another project's directory.
- Keep this repository free of machine-specific paths, credentials and
  personal details.

## Standards

Python follows [project-standards/python](https://github.com/locusipse/project-standards/tree/main/python), and the plugins
[project-standards/plugins](https://github.com/locusipse/project-standards/tree/main/plugins). Both guides were written from this
repository; change the guide when a rule here changes.

## Documentation

The rules are in [project-standards/general/documentation.md](https://github.com/locusipse/project-standards/blob/main/general/documentation.md).
This repository adds:

- Planar's spec, architecture and ADRs live in products, in
  [planar/](https://github.com/locusipse/products/tree/main/planar/): the [spec](https://github.com/locusipse/products/blob/main/planar/specs/spec.md),
  [methodology](https://github.com/locusipse/products/blob/main/planar/specs/methodology.md),
  [architecture](https://github.com/locusipse/products/blob/main/planar/architecture/architecture.md) and [ADRs](https://github.com/locusipse/products/blob/main/planar/adrs/README.md).
  They moved there in change P-53 (2026-12-10); this repository keeps none of
  its own. A change to how Planar works updates them in products, as its own
  pull request with the same change ID
  ([changes](https://github.com/locusipse/project-standards/blob/main/general/changes.md)).
- A build decision gets an ADR in [planar/adrs/](https://github.com/locusipse/products/blob/main/planar/adrs/README.md).
- Update affected documentation in the same change as behavior, interfaces,
  commands, configuration, or test coverage. For eval changes, check
  [docs/evals/](docs/evals/README.md) when a case, launch path, verifier,
  evidence format, or reported metric changes.
- Write for someone new to the area. Lead with the purpose, define unfamiliar
  terms, and use concrete examples. Use Mermaid when a workflow or ownership
  boundary is easier to follow as a diagram. Link to the relevant source and
  keep examples and diagrams aligned with it.
- Distinguish current behavior, planned work, and historical results. For
  eval claims, name the evidence and the scope it supports. Preserve frozen
  case inputs and historical results through the existing evidence workflow.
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

The `evals/` workspace is outside the installed plugin. Use `make evals-setup`
for locked dependencies, `make evals-test` or `make evals` for model-free tests,
and `make evals-plan` for preflight (set `EVALS_PROJECT_DIR` to the selected
project and override `CASE` when needed). Live `make evals-run` requires the
same project selection, explicit authorization and a matching existing review
gate; preserve the gate and recovery checks. See the [evaluation guide](docs/evals/README.md)
for the harness and measurements, and the [evaluation workspace](evals/README.md)
for output roots, gate preparation and recovery. Keep secrets and ignored
outputs out of commits and preserve the engine-free spec plugin.

## Commits

- Sign off every commit (`git commit -s`).
- Bug fixes: commit a failing test first with a subject starting
  `Red test:`, then the fix ([git rules](https://github.com/locusipse/project-standards/blob/main/general/git.md)).
- Stage explicit paths. Do not use `git add -A` or `git add .`.
- Do not add AI co-author trailers to commit messages.
