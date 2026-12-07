# ADR 0006 — Two ways to run the loop: skill mode and workflow mode

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-11-15 in commit `dfde8d4`

## Context

The execution loop can be driven by Planar's own skills and subagents, or by
a Claude Code dynamic workflow, which can make dispatches in parallel.

## Decision

- Both modes run the same steps over the same packets, agents and task
  records, read the same profile, and a run begun in one mode can be
  continued in the other from the records. Skill mode is the default.
- In workflow mode the script makes the dispatches the orchestrator names and
  writes nothing; the orchestrator is the only writer of task records,
  packets and checkboxes.
- Workflow mode is used only when the session has the Workflow tool and
  `CLAUDE_CODE_DISABLE_WORKFLOWS` is not set; otherwise the run uses skill
  mode and says so.
- Workflow mode is Claude-only.

## Consequences

- The records, not the mode, carry a run's state.
- Codex runs skill mode only.

## Source

- [architecture.md, "Two ways to run the loop"](../architecture.md#two-ways-to-run-the-loop)
  and [methodology.md, "Skill mode and workflow mode"](../methodology.md#skill-mode-and-workflow-mode).
- Commit `dfde8d4` (2026-11-15), which recorded "Workflow mode is
  Claude-only".
