# ADR 0007 — The dedicated orchestrator route, on its verified surface only

**Status** · Accepted by the owner on 2026-12-07, recording decisions made on 2026-11-29 and 2026-11-30 in commits `ecc96ee` and `98a39da`

## Context

Under a profile with `driver: orchestrator`, the session dispatches an
orchestrator that drives a round. For the chat to stay free while a round
runs, the orchestrator must wait for its own dispatches. Whether a dispatch
blocks until the agent returns differs by host and surface.

## Decision

- On Codex, a `driver: orchestrator` profile with the minimal topology runs
  its rounds through a dedicated orchestrator, on the verified surface only:
  the terminal Codex app (codex-tui) attached to the shared Codex app-server
  daemon, codex-cli 0.172.0 or newer, with v2 child agents. Other surfaces are
  refused, including a standalone terminal `codex`.
- The session is the orchestrator's parent. The operator steers by a stop request or a drafted amendment, applied at a
  stopped boundary.
- On Claude Code's interactive CLI no dispatch blocks, so the run skill
  refuses a skill-mode run whose profile sets `driver: orchestrator`, until a
  later amendment verifies how an orchestrator waits there.
- `driver: session` is the opt-out on both hosts.

## Consequences

- The shipped `minimal` profile stays session driven and runs everywhere.
- The shipped `basic` and `basic-parallel` profiles are refused in skill mode
  on Claude Code's interactive CLI.
- The route's own acceptance, its live checks, is still pending
  ([spec.md, "Status"](../spec.md#status)).

## Source

- `README.md`, "Installation and status", the last two paragraphs, now in
  [spec.md, "Status"](../spec.md#status).
- [references/hosts.md](../../plugins/planar/references/hosts.md) and the
  [run skill](../../plugins/planar/skills/run/SKILL.md), "Check 1. The
  profile".
- Commits `ecc96ee` (2026-11-29, the Codex route) and `98a39da` (2026-11-30,
  the Claude Code refusal).
