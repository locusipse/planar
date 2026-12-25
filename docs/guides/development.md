# Development commands

The commands to run before reporting a change done are in
[AGENTS.md](../../AGENTS.md#development-commands) and in its routing table.
This guide adds the detail of the ledger and plugin targets.

Run commands from the repository root or the worktree containing the Makefile.
`make` defaults to `make help`.

## Ledger

Run `make ledger-test` for the work ledger, the repository scan, facts and
Git hook integration.

The scan and facts scenarios are written once, in `ledger/observe_cases.py`.
`ledger/test_observe.py` runs them on the Python CLI, and `native/test_cli.py`
(`make native-test`) on the executable, next to a check that both CLIs print
the same JSON and text. Each scenario makes its own Git repositories in a
temporary directory and needs only `git`; none calls the network. The
native handler tests in `native/handlers_test.zig` cover facts and the scan on
a temporary ledger.

Schema changes are new migration pairs in `migrations/`; `make sqlx-test`
applies and reverts them with `sqlx` and the executable.

## The Go program

The Go program in `cmd/planar/` and `internal/` is to replace the Zig
executable and behaves the same. It needs only Go: `go.mod` names the
toolchain and the dependencies are in `vendor/`.

- `make go-build` builds `go-out/planar`.
- `make go-test` builds it, then runs gofmt, `go vet`, `go test ./...` and
  `native/test_cli.py` on it.
- `make go-matrix` cross-compiles it to `go-out/<os>-<arch>/planar` for darwin
  and linux, arm64 and amd64.

With `PLANAR_ORACLE` set to a released `planar`, `go test ./...` also compares
the two, each on a ledger in a temporary folder. `make sqlx-test` and
`make plugin-test` build the Zig executable. To check the Go program instead,
run `sh native/test_sqlx.sh go-out/planar` and
`PLANAR_BIN="$PWD/go-out/planar" python3 -m unittest discover -s evals/ledger -t .`.

One difference is known. Started with standard output closed (`>&-`), the Zig
executable fails with `WriteFailed`; the Go program succeeds, because the Go
runtime opens `/dev/null` in its place.

## The planar plugin

Run `make plugin-test` after changing `plugins/planar/` or `evals/ledger/`. It
builds the native CLI and runs the plugin's model-free tests with it: every
`planar` line in a skill or reference must parse, no plugin file may name a
private path or a lease command, each skill's command sequence must give the
expected ledger state on a scratch ledger, and the manifests and skills must
keep their form. To try the plugin in Claude Code without installing it, run
`claude --plugin-dir ./plugins/planar`.

`make install HOST=claude` or `make install HOST=codex` adds this
repository's marketplace to the host and installs the plugin as
`planar@planar`; `make uninstall HOST=...` removes it. Both change the host's
configuration.
