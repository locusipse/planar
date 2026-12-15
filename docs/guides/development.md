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
