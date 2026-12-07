# ADR 0002 — Three scoped scripts

**Status** · Accepted by the owner on 2026-12-07, recording decisions made on 2026-11-15, 2026-11-21 and 2026-12-01 in commits `dfde8d4`, `0a72acc` and `1a000ef`

## Context

[ADR 0001](0001-no-engine-markdown-is-the-source-of-truth.md) keeps Planar
free of an engine, and every step is done by a skill or an agent. Three steps
needed a script to be done safely: making a workflow's dispatches, condensing
and redacting session logs, and bounding long shell steps.

## Decision

Planar ships three scripts, and no others:

- `plugins/planar/workflows/run.js`, the workflow script of workflow mode. It
  makes the dispatches the orchestrator names, hands their results back, holds
  no order of steps and writes nothing.
- `plugins/planar/scripts/introspect-digest.py`, the digest helper of process
  introspection. It only reads session logs and writes redacted digests to
  project scratch. It is recorded as a gap with its reason.
- `plugins/planar/scripts/watchdog.py`, which runs a long shell step under the
  limits of its declared kind, kills only by that kind's rules, and writes
  only a heartbeat file to project scratch.

An agent may still write a throwaway script to get a step done.

## Consequences

- Each script has a narrow, stated write scope, checked in review.
- A new shipped script needs a new decision.

## Source

- [architecture.md, "The short version"](../architecture.md#the-short-version)
  (the paragraph "There is no engine binary ...") and
  ["What is deliberately missing"](../architecture.md#what-is-deliberately-missing)
  ("Two scoped exceptions").
- `README.md`, the `/planar:introspect` paragraph ("the recorded, scoped
  exception to the no-engine rule"), now in [spec.md](../spec.md#amendments-introspection-and-review-roles).
- Commits `dfde8d4` (2026-11-15, the workflow script), `0a72acc` (2026-11-21,
  the digest helper) and `1a000ef` (2026-12-01, the watchdog).
