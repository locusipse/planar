# ADR 0011 — Independent work ledger

**Status** · Proposed

## Context

The repository ships a Markdown spec plugin and a work ledger. A workspace
must be able to adopt the ledger while its existing hooks and agents continue
using their current commands.

## Decision

The ledger ships as an independent CLI backed by SQLite. The initial
implementation uses Python’s standard library. A workspace can pin the CLI
and translate its commands. The spec plugin keeps its own Markdown storage.
The ledger performs no model calls or workflow execution.

A work item has one writable home. An explicit handoff freezes the source
before the destination can accept the item. Git hooks durably publish commit
receipts before the Git process exits. The next ledger command ingests them.

## Consequences

The CLI runs on hosts with Python 3.12+ and SQLite. Operators use their
existing authenticated access to a private ledger host. A destination
accepts transfer packets from trusted operators. Restoring a backup requires
retiring the old writer and accounting for subsequent transfers.

## Source

The [ledger interface](../spec.md#local-work-ledger) describes the shipped
commands. [Implementation and checks](https://github.com/locusipse/planar/pull/14)
cover the source and destination transactions.
