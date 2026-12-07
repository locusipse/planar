# ADR 0008 — The conductor is a separate plugin

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-12-01 in commit `2753f26`

## Context

The conductor starts Planar runs in host sessions, follows them by reading
Planar's files and answers for the operator within an authority line.

## Decision

- The conductor is its own plugin, under `plugins/conductor/`, with its own
  namespace.
- Planar knows nothing of the conductor: it never calls it, depends on
  nothing in it and keeps working without it.
- The conductor reads Planar's project files, acts only through inputs
  Planar already accepts, and writes only under its own state directory,
  `<home>/conductor/`, never inside a Planar project.

## Consequences

- Planar can be installed and used without the conductor or impulsor.
- A change to the conductor needs no change to Planar.

## Source

- [plugins/conductor/README.md, "How it relates to Planar"](../../plugins/conductor/README.md#how-it-relates-to-planar)
  and ["State"](../../plugins/conductor/README.md#state).
- `README.md`, "Repository layout".
- Commit `2753f26` (2026-12-01).
