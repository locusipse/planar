# Architecture decision records

An ADR records why a lasting build choice was made: what Planar depends on,
what it ships, where it writes, and which hosts and surfaces it supports. What
Planar does is in the [spec](../spec.md); how it is built is in the
[architecture](../architecture.md).

The ADRs 0001 to 0010 were written on 2026-12-07 from decisions already
recorded in this repository, and the owner accepted them on 2026-12-07; each
names the date and place its decision was first recorded.

## Index

| ADR | Title | Status |
|---|---|---|
| [0001](0001-no-engine-markdown-is-the-source-of-truth.md) | No engine: Markdown specs are the source of truth | Accepted |
| [0002](0002-three-scoped-scripts.md) | Three scoped scripts | Accepted |
| [0003](0003-project-files-live-outside-the-repository.md) | Project files live outside the project repository | Accepted |
| [0004](0004-plugins-under-plugins-directory.md) | Each plugin under `plugins/<name>/`, the catalog at the root | Accepted |
| [0005](0005-one-core-two-manifests.md) | One Markdown core, packaged for Claude Code and Codex | Accepted |
| [0006](0006-skill-mode-and-workflow-mode.md) | Two ways to run the loop: skill mode and workflow mode | Accepted |
| [0007](0007-dedicated-orchestrator-route.md) | The dedicated orchestrator route, on its verified surface only | Accepted |
| [0008](0008-the-conductor-is-a-separate-plugin.md) | The conductor is a separate plugin | Accepted |
| [0009](0009-one-run-per-project.md) | One run per project, without claims or leases | Accepted |
| [0010](0010-live-evals-behind-a-gate.md) | Live evals run only behind authorization and an independent gate | Accepted |
| [0011](0011-independent-work-ledger.md) | Independent work ledger | Proposed |
| [0012](0012-native-ledger-executable.md) | Standalone Zig ledger executable | Accepted |
| [0013](0013-deprecate-the-spec-and-conductor-plugins.md) | Deprecate the spec and conductor plugins | Accepted |

## Add or supersede a decision

1. Copy the [template](template.md) to the next unused `NNNN-short-title.md`
   and add it to the index with status **Proposed**.
2. State the problem, the decision, the trade-offs and the consequences, and
   say where the decision was recorded.
3. Mark it **Accepted** once the owner adopts it. Accepted ADRs are not
   edited: to replace one, add a new record, mark the old one
   **Superseded by NNNN**, and link the two.
