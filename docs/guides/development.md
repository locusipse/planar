# Development commands

The commands to run before reporting a change done are in
[AGENTS.md](../../AGENTS.md#development-commands) and in its routing table.
This guide adds the detail of the ledger and evaluation targets.

## Ledger

Run `make ledger-test` for the work ledger and Git hook integration.

## The ledger plugin

Run `make plugin-test` after changing `plugins/ledger/` or `evals/ledger/`. It
builds the native CLI and runs the plugin's model-free tests with it: every
`planar` line in a skill or reference must parse, no plugin file may name a
private path or a lease command, each skill's command sequence must give the
expected ledger state on a scratch ledger, and the manifests and skills must
keep their form. To try the plugin in Claude Code without installing it, run
`claude --plugin-dir ./plugins/ledger`; installing it changes the host's
configuration (`make install HOST=claude PLUGIN=ledger`).

Run commands from the repository root or the worktree containing the Makefile.
`make` defaults to `make help`. Installing and removing the deprecated
plugins is in [plugin installation](plugin-installation.md#from-a-local-checkout).

## Evaluations

`make evals-setup` installs the locked dependencies with uv. `make evals-test`
and `make evals` run model-free tests, including the registered no-fault
clean-work-review case. Its synthetic controls do not establish a live pass.
`make evals-plan` preflights the default `fresh-interrupted-review` case; set
`EVALS_PROJECT_DIR` to the selected Planar project directory and set `CASE`
to select another supported case. Preflight refuses a mismatched historical
frozen candidate; it does not refreeze or approve it.

A live `make evals-run` requires explicit authorization and an existing matching
independent review gate, supplied through `AUTH_FILE` and `REVIEW_FILE`, and the
selected `EVALS_PROJECT_DIR`. The independent review is held by the
`gate-reviewer` role (or, until the role is loaded, by the independent reviewer
that [the evaluation workspace](../../evals/README.md) describes); `REVIEW_FILE`
stays the launcher's one-use review file, which the gate reviewer's report does
not write or replace. New jobs and consumed-review records default to that
project's `scratch/scratch-evals`; set `EVALS_OUTPUT_ROOT` to choose an
explicit owned output root. Place the review file under the selected project's
`reviews/` directory and use the original output root for manual recovery. See
the [evaluation guide](../evals/README.md) for the harness, case coverage and
measurement definitions, and the [evaluation workspace](../../evals/README.md)
and [Planar evaluation notes](../../evals/planar/README.md) for gate
preparation, recovery and diagnostic limits. These diagnostics do not
establish full acceptance.

Experimental schema-2 comparisons use the separate
[experiment CLI](../../evals/planar/README.md#experimental-schema-2-execution),
with image preparation, exact reservations and independent one-use gates. A
bounded live Codex comparison passed two trials per package variant. The
experiment CLI owns this workflow, including reconciliation and reporting.
