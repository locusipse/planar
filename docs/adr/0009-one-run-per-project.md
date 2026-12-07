# ADR 0009 — One run per project, without claims or leases

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-11-14 in commit `65c0694` (`docs/architecture.md`)

## Context

The archived Planar had claims with time-limited leases, so that two agents
never worked on the same task at once
([ADR 0001](0001-no-engine-markdown-is-the-source-of-truth.md)).

## Decision

One run works a project at a time, though that run may code several tasks in
parallel. There is no claim or lease mechanism.

## Consequences

- Each task record has a single writer, whoever drives the loop.
- Before a replacement run, the operator confirms that the previous driver
  and its children have stopped; a run that sees the records change before its
  first write stops.

## Source

- [architecture.md, "What is deliberately missing"](../architecture.md#what-is-deliberately-missing)
  ("No claims or leases"), added in commit `65c0694` (2026-11-14).
