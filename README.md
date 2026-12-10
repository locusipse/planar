# Planar

Planar is the ledger of in-flight work. It records who holds each piece of
work and the context another person or agent needs to pick it up.

## Install the standalone CLI

Download the executable for your host and `SHA256SUMS` from the
[0.1.0-native.6 release](https://github.com/locusipse/planar/releases/tag/v0.1.0-native.6).
Run the matching command in your download directory and compare its output
with the entry for that filename in `SHA256SUMS`.

| Host | Verify the download |
|---|---|
| macOS on Apple silicon | `shasum -a 256 planar-aarch64-macos` |
| Linux on ARM64 | `sha256sum planar-aarch64-linux-musl` |

Once the checksum matches, install the executable at a persistent path.
For example, on macOS:

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 planar-aarch64-macos "$HOME/.local/bin/planar"
"$HOME/.local/bin/planar" --version
"$HOME/.local/bin/planar" --directory ./work-ledger orient --offline
```

On Linux, use `planar-aarch64-linux-musl` as the source for `install`.
The binary includes SQLite. Git capture requires Git. For a source build,
run `git submodule update --init` once, then `make native`; see the
[standalone CLI](docs/spec.md#standalone-executable).

The Python CLI is also available from this checkout with Python 3.12 or newer:

```sh
ledger/planar --directory ./work-ledger import workspace-export.json
ledger/planar --directory ./work-ledger history --search handoff
```

Choose a private directory outside a tracked working tree. A new ledger can
also start empty. See the [local CLI](docs/spec.md#local-work-ledger) for
writes, commit attribution, exports and the read-only snapshot reader.

This repository still ships the spec-writing plugin for Claude Code and
Codex under the name `planar`, and the conductor plugin. Both are deprecated
([ADR 0013](docs/adr/0013-deprecate-the-spec-and-conductor-plugins.md)):
they serve only projects already under way. Write new specs with
[Forma](https://github.com/locusipse/forma); loops run in Centurion. The
installation instructions below apply to the deprecated plugin.

## What Planar was

Planar began as a local command-line tool backed by a single SQLite database.
It is archived read-only (see [Acknowledgement](#acknowledgement)), and why
the spec plugin has no engine is recorded in
[ADR 0001](docs/adr/0001-no-engine-markdown-is-the-source-of-truth.md).

## How the deprecated plugin works

The plugin stores specs as files and runs inside the host:

- Markdown specs are the source of truth;
- skills and agents carry the workflow;
- the same plugin package carries host instructions for Claude Code and Codex.

Where an engine would clearly have helped, that gap is recorded rather than
patched over, so that any future tooling has to show it is needed first.

What the plugin does, its commands, the method and its review roles are in the
[spec](docs/spec.md).

## Repository layout

The installable plugin lives in [`plugins/planar/`](plugins/planar/). Its
manifest, skills, agents, profiles and references are scoped to that directory.
The repository marketplace points to it, and its namespace remains `planar`.
Other plugins can live alongside it under `plugins/`, each with its own
manifest name. The [conductor](plugins/conductor/README.md) starts and follows
Planar runs in host sessions through impulsor. Planar does not depend
on it.

## Installation and status

To install from the repository marketplace in Claude Code, add the marketplace
and install its plugin:

```sh
claude plugin marketplace add rdrsss/planar
claude plugin install planar@planar
```

For a local checkout, `make install-claude` adds this checkout as the
marketplace and installs its plugin; `make uninstall-claude` removes the plugin
while retaining its data. `make install-codex` and `make uninstall-codex` do
the same for Codex. These targets change the selected host's user configuration;
they leave the marketplace registered on uninstall. Run `make help` for the
no-model evaluation commands. A marketplace with the same name may already be
registered to another source; resolve that in the host CLI before installation.

Restart Claude Code to load it. For local development, run
`claude --plugin-dir ./plugins/planar` from the repository root.

What has been verified on Claude Code and on Codex, and what is still
pending, is in the spec's [Status](docs/spec.md#status). See the
[spec](docs/spec.md), [architecture](docs/architecture.md) and
[methodology](docs/methodology.md) for what Planar does, how it is put
together and how work is done with it.

## Development

Run `make ledger-test` for the work ledger and Git hook integration.

Run commands from the repository root or the worktree containing the Makefile.
`make` defaults to `make help`. For local installation or removal, use
`make install HOST=codex` or `make uninstall HOST=claude` (the generic targets
require `HOST=codex` or `HOST=claude`). The explicit `install-codex`,
`uninstall-codex`, `install-claude` and `uninstall-claude` targets are also
available; see the installation notes above before changing a host configuration.

`make evals-setup` installs the locked dependencies with uv. `make evals-test`
and `make evals` run model-free tests, including the registered no-fault
clean-work-review case. Its synthetic controls do not establish a live pass.
`make evals-plan` preflights the default `fresh-interrupted-review` case; set `EVALS_PROJECT_DIR` to the selected Planar
project directory and set `CASE` to select another supported case.
Preflight refuses a mismatched historical frozen candidate; it does not
refreeze or approve it.

A live `make evals-run` requires explicit authorization and an existing matching
independent review gate, supplied through `AUTH_FILE` and `REVIEW_FILE`, and the
selected `EVALS_PROJECT_DIR`. The independent review is held by the
`gate-reviewer` role (or, until the role is loaded, by the independent reviewer
that [the evaluation workspace](evals/README.md) describes); `REVIEW_FILE` stays
the launcher's one-use review file, which the gate reviewer's report does not
write or replace. New jobs and consumed-review records default to
that project’s `scratch/scratch-evals`; set `EVALS_OUTPUT_ROOT` to choose an
explicit owned output root. Place the review file under the
selected project's `reviews/` directory and use the original output root for
manual recovery. See the [evaluation guide](docs/evals/README.md) for the harness,
case coverage and measurement definitions, and the
[evaluation workspace](evals/README.md) and [Planar evaluation notes](evals/planar/README.md)
for gate preparation, recovery and diagnostic limits. These diagnostics do not
establish full acceptance.

Experimental schema-2 comparisons use the separate
[experiment CLI](evals/planar/README.md#experimental-schema-2-execution), with
image preparation, exact reservations and independent one-use gates. A bounded
live Codex comparison passed two trials per package variant. The experiment CLI
owns this workflow, including reconciliation and reporting.

## Acknowledgement

The original Planar, with its full history, source, design documents and
specifications, is preserved read-only at
[rdrsss/planar-archive](https://github.com/rdrsss/planar-archive). Much of
what is here was learned there. Its
[acknowledgements](https://github.com/rdrsss/planar-archive#acknowledgements)
thank the people who shaped it.
