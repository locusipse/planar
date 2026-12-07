# ADR 0010 — Live evals run only behind authorization and an independent gate

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-11-16 in commit `500064c`

## Context

The evaluation harness is Python, with its own dependencies.

## Decision

- The `evals/` workspace stays outside the installed plugin, with dependencies
  locked and installed by uv.
- `make evals-test`, `make evals` and `make evals-plan` are model-free.
- A live `make evals-run` requires explicit authorization and an existing
  matching independent one-use review gate (`AUTH_FILE`, `REVIEW_FILE`) and a
  selected project directory. Preflight refuses a mismatched frozen
  candidate; it does not refreeze or approve it.

## Consequences

- No live run starts by accident from a model-free command.
- The gate and recovery checks are kept when the harness changes.

## Source

- `AGENTS.md`, "Development commands"; `README.md`, "Development".
- [evals/README.md, "Gate reviews, releases and audits"](../../evals/README.md#gate-reviews-releases-and-audits).
- Commit `500064c` (2026-11-16).
