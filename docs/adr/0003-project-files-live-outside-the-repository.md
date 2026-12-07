# ADR 0003 — Project files live outside the project repository

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-11-14 in commit `65c0694` (`docs/architecture.md` and `docs/methodology.md`)

## Context

Planar writes specs, a task list and task records for each piece of work.

## Decision

- Each project's files live in one self-contained directory,
  `~/.planar/projects/<project>/` by default, moved by `PLANAR_HOME` or the
  settings file.
- By default Planar puts nothing in the project's own repository.
- Replication into the repository (by default `docs/planar/<project>/`) is off
  by default and turned on per project. It is one way, a copy of regular files
  with machine paths replaced, and leaves out `project.yaml`, scratch and
  worktrees.

## Consequences

- Specs are not versioned or published with the code unless replication is
  on. That is the accepted default.
- Planar's own working spec set lives at `~/.planar/projects/planar/`, so the
  spec IDs that the references cite (such as `PRD-R9` or `TS-25.5`) cannot be
  resolved from a clone of this repository.

## Source

- [architecture.md, "The Planar directory"](../architecture.md#the-planar-directory)
  and ["Replication"](../architecture.md#replication), and
  [methodology.md, "Replication"](../methodology.md#replication), added in
  commit `65c0694` (2026-11-14).
- `AGENTS.md`, "Working rules" (the bullet on `~/.planar/projects/<project>/`).
