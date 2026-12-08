# ADR 0012 — Distribute the work ledger as a standalone executable

**Status** · Accepted

## Context

CI jobs, engineers and Git hooks need to run the same version of the ledger
without installing Python or locating a checkout.

## Decision

Build a native Zig executable with a pinned compiler and SQLite linked into
the artifact. Start with orientation and durable commit capture. The binary
reads the current marked v2 database and shares the schema and receipt
format with the Python CLI. Keep the workspace launcher pinned to the
reference implementation while the remaining commands are ported and
verified.

## Consequences

Each supported OS and architecture needs an artifact and an execution test.
SQLite upgrades require rebuilding the binary. The reference CLI supplies
the comparison for user-visible output and stored data. Git supplies commit
metadata. GitHub PR status checks use the optional authenticated gh CLI.

## Source

Owner decision, December 8, 2026. The [native CLI contract](../spec.md#standalone-executable)
records the first working commands and verification procedure.
