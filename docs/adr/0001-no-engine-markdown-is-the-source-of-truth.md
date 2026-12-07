# ADR 0001 — No engine: Markdown specs are the source of truth

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-11-14 in commit `f690cae` (`AGENTS.md` and `README.md`)

## Context

Planar began as a local command-line tool backed by one SQLite database, with
claims and leases, sync with Markdown files and issue trackers, and a last
implementation as a C++26 rewrite with a Lua workspace format. The engine came
to cost more than it gave back: its constraints shaped the agent workflows
instead of serving them, and small scripts could reproduce much of what it
produced. That tool is archived read-only at
[rdrsss/planar-archive](https://github.com/rdrsss/planar-archive).

## Decision

- Planar has no engine binary, no database and no compiled workspace format.
- Markdown specs are the source of truth. Skills and agents carry the
  workflow and cite the spec sections they implement.
- When a step would have been safer, faster or simpler with an engine, a
  database or a compiled format, the gap is recorded with its evidence
  (`/planar:gap`, the project's `gaps.md`) instead of building the tool.
  Tooling is added only where that record shows it is needed.
- The archived engine, its binaries, migrations and Lua compile step are not
  copied into this repository.

## Consequences

- Every state that must outlast a session is a Markdown file a person can
  read: specs, the task list and the task records.
- Checks that a database would enforce, such as unique IDs, are done by the
  spec checker agent with a saved counting script.
- Shipped scripts are exceptions, each recorded in its own decision
  ([0002](0002-three-scoped-scripts.md)).

## Source

- `AGENTS.md`, "What this repository is" and "Working rules" (first bullet),
  and `README.md`, then "What Planar was" and "What Planar is now", added in
  commit `f690cae` (2026-11-14).
- [architecture.md, "What is deliberately missing"](../architecture.md#what-is-deliberately-missing)
  and [methodology.md, "When the method falls short"](../methodology.md#when-the-method-falls-short),
  added in commit `65c0694` (2026-11-14).
