# Contributing to Planar

The organization's code of conduct and security policy apply; GitHub links
them from this repository.

## Prerequisites

- Zig, at the version pinned in [.zig-version](.zig-version), for the
  standalone CLI (`make native`).
- Python 3.12 or newer for the Python CLI in `ledger/`.
- Git, for commit capture and its tests.
- uv, for the evaluation workspace (`make evals-setup`).
- The linters the native checks run (SQLFluff, Zig fmt and ZLint), and the
  `sqlx` command-line tool for `make sqlx-test`; see the
  [routing table](AGENTS.md#context-routing-table).

## Build and test

Run the commands in [AGENTS.md](AGENTS.md#development-commands) and the ones
its [routing table](AGENTS.md#context-routing-table) names for the area you
change before pushing. They are the gate: CI does not run by itself. The
[development guide](docs/guides/development.md) has the detail of the ledger
and evaluation targets.

## Pull requests

- One logical change per pull request, on a branch named by intent
  (`feat/`, `fix/`, `ref/`, `docs/`, `test/`, `build/`).
- Add an entry under `## Unreleased` in [CHANGELOG.md](CHANGELOG.md) for any
  change a user can see.
- Give the result of the verify commands in the pull request.
- Say when a change breaks compatibility.
- Sign off every commit (`git commit -s`).
- For a bug fix, commit a failing test first with a subject starting
  `Red test:`, then the fix.
- The spec and conductor plugins are deprecated
  ([ADR 0013](https://github.com/locusipse/products/blob/main/planar/adrs/planar-0013-deprecate-the-spec-and-conductor-plugins.md)):
  add no feature to either.

## Reporting bugs

Open an issue with your versions, your platform and a minimal reproduction.
Report security issues privately, as the security policy says, not in an
issue.
