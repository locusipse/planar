# Development commands

The commands to run before reporting a change done are in
[AGENTS.md](../../AGENTS.md#development-commands) and in its routing table.
This guide adds the detail of the ledger and plugin targets.

Run commands from the repository root or the worktree containing the Makefile.
`make` defaults to `make help`.

## Build

The program needs only Go: `go.mod` names the toolchain and the dependencies
are in `vendor/`. No C compiler is needed.

- `make build` builds `go-out/planar`.
- `make dist` builds the release files into `dist/`, with their checksums in
  `dist/SHA256SUMS`. The Linux files are statically linked.
  It also writes `dist/THIRD-PARTY-NOTICES.txt`, the licences of the third-party
  code in the program, with `scripts/notices.sh`; it goes with the files
  wherever they are distributed. A vendored module without a licence stops it.
  Code or data that no vendored licence file covers is in
  `licenses/third-party/`.

| File | Host |
|---|---|
| `planar-aarch64-macos` | macOS on Apple silicon |
| `planar-x86_64-macos` | macOS on x86-64 |
| `planar-aarch64-linux-musl` | Linux on ARM64 |
| `planar-x86_64-linux-musl` | Linux on x86-64 |

The version is the `version` constant in `cmd/planar/main.go`. Neither Git
ignored folder, `go-out/` or `dist/`, is committed, and no target publishes a
release.

The workflow `.github/workflows/ledger.yml` runs `sql-lint`, `test`,
`plugin-test`, `sqlx-test` and `dist`. It runs only when started by hand.

## Tests

`make test` builds the program, then runs gofmt, `go vet`, `go test ./...` and
the black-box tests in `tests/cli/` on the built program. Those tests need
Python's standard library and Git, use temporary folders and call no network.
`terminal.py` runs the program in a pseudo-terminal for the tests of
`planar map`, with a stand-in for `forma`, and of `planar explorer`, with a
stand-in for `planar-explorer`. One test builds the real page from the checkout
of it that `PLANAR_EXPLORER_REPO` names, and is skipped when that is unset; it
needs Node.js 22 or later and npm, which may download the development tools.
`PLANAR_BIN` names another executable for them. A released program refuses a
ledger with migrations newer than its own, so the comparisons revert the newest
migration before it reads a file this program wrote.

- `tests/cli/expected/` holds expected results, with paths, times, IDs and
  commit hashes replaced by names. They were written from the Python CLI that
  Planar started as; change one only when the behavior is meant to change.
- `tests/cli/released/` holds a ledger, packets, an export and a hook written
  by release 0.1.0-native.11 from invented data. `test_compat.py` checks that
  the program still reads them.
- With `PLANAR_ORACLE` set to a released `planar`, `go test ./...` and
  `tests/cli` also compare the two, each on a ledger in a temporary folder.

`make sqlx-test` applies and reverts the migrations in `migrations/` with both
`sqlx` and the program. `make sql-lint` runs SQLFluff on the migrations and on
`internal/store/sql/`.

One difference from the releases up to 0.1.0-native.11 is known. Started with
standard output closed (`>&-`), those fail with `WriteFailed`; the program now
succeeds, because the Go runtime opens `/dev/null` in its place.

## The planar plugin

Run `make plugin-test` after changing `plugins/planar/` or `evals/ledger/`. It
builds the CLI and runs the plugin's model-free tests with it: every
`planar` line in a skill or reference must parse, no plugin file may name a
private path or a lease command, each skill's command sequence must give the
expected ledger state on a scratch ledger, and the manifests and skills must
keep their form. To try the plugin in Claude Code without installing it, run
`claude --plugin-dir ./plugins/planar`.

`make install HOST=claude` or `make install HOST=codex` adds this
repository's marketplace to the host and installs the plugin as
`planar@planar`; `make uninstall HOST=...` removes it. Both change the host's
configuration.
