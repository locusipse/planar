# Contributing to Planar

The organization's code of conduct and security policy apply; GitHub links
them from this repository.

## Prerequisites

- Go; [go.mod](go.mod) names the toolchain. No C compiler is needed.
- Python 3.12 or newer, standard library only, for the command-line and plugin
  tests.
- Git, for the repository scan, commit capture and their tests.
- SQLFluff for `make sql-lint`, and the SQLite-enabled `sqlx` command-line tool
  for `make sqlx-test`.

## Build and test

Run `make build` and `make test`, and the commands the
[routing table](AGENTS.md#context-routing-table) names for the area you change,
before pushing. They are the gate: CI does not run by itself. The
[development guide](docs/guides/development.md) has the detail of each target.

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

## Reporting bugs

Open an issue with your versions, your platform and a minimal reproduction.
Report security issues privately, as the security policy says, not in an
issue.
