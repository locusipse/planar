# Tasks: Planar's CLI on etcli

**Shape:** Forma Baseline 0.1.0. **Version:** v1, draft. Implements
[prd.md](prd.md) through [tech-spec.md](tech-spec.md),
[layout.md](layout.md) and [testing-spec.md](testing-spec.md). Each task is
one signed-off commit (or a short series) on a `ref/` branch with a draft
pull request; the owner merges. Every code task also runs the common checks
TEST-C1 to TEST-C3.

## Ordered tasks

| Task ID | Depends on | Cites | Touches | Checks |
|---|---|---|---|---|
| T-001 | — | PRD-R6; TS-1; D-1, D-2, D-4 | LAY-1, LAY-2, LAY-3, LAY-4, LAY-5, LAY-6 | TEST-10, TEST-7 |
| T-002 | — | PRD-R2; TS-8 | LAY-20 | TEST-2 (exit codes and the handler-error line only), TEST-7 |
| T-003 | T-002 | PRD-R2, PRD-R4; TS-4, TS-5 | LAY-7, LAY-8, LAY-9, LAY-10 | TEST-7 |
| T-004 | T-001, T-003, P-2 | PRD-R1 to PRD-R5, PRD-R7; TS-2, TS-3, TS-4, TS-6, TS-7, TS-8 | LAY-2, LAY-7, LAY-11 to LAY-17, LAY-19, LAY-20 | TEST-1, TEST-2, TEST-3, TEST-4, TEST-5, TEST-6, TEST-7, TEST-8 |
| T-005 | T-004 | PRD-R4, PRD-R7; TS-8 | LAY-3, LAY-18 | TEST-9 |
| T-006 | T-005 | PRD-R8; TS-9 | LAY-21 | TEST-11 |
| T-007 | T-006, P-3 | PRD-R9; TS-10 | LAY-2 | TEST-12 |

### What each task does

- **T-001: the build.**
  - Add the submodule at `v0.2.0`, `build.zig` and `build.zig.zon`.
  - Switch the Makefile's `native` to `zig build`, and check out submodules
    in the workflow.
  - `native/main.zig` still parses by hand: only the build changes.
  - `build.zig` adds the `cli` import already, unused until T-004.
- **T-002: pin today's contract.** Add to `test_cli.py` the exact exit
  codes of TEST-2, plus the `error: planar: <ErrorName>` line for
  handler errors. Both hold on today's binary. The one-line parse error
  is etcli's and comes with T-004.
- **T-003: take the shared steps out of `run()`.** Add `context.zig`,
  `session.zig` and `output.zig` (TS-4, TS-5) and call them from today's
  `run()`. Parsing and dispatch are unchanged; every test passes as
  before. This makes T-004's diff the parsing change alone.
- **T-004: the tree and the handlers.**
  - Move the submodule to the P-2 commit, the merge of etcli-zig#20.
  - Write `handlers/` and `handlers.zig`, each handler file with its parse
    test, and rewrite `main.zig` (TS-2, TS-3, TS-4).
  - Delete `usage`, `Options` and `work.parse` (TS-6), and replace
    today's `run()` with the `run` of TS-3.
  - In `test_cli.py`, add TEST-3 to TEST-6 and the one-line stderr of
    TEST-2.
  - TEST-6 depends on O-1.
- **T-005: run tests.** Add `handlers_test.zig` to `zig build test`
  (TS-8).
- **T-006: documentation.** The docs of TS-9; register this spec in the
  routing table.
- **T-007: v0.3.0.** Move the submodule to the tag once etcli-zig has
  tagged it (P-3).

## Task graph

```mermaid
flowchart LR
  P2["P-2 etcli: cli.writeHelp"] --> T4
  T1["T-001 build"] --> T4
  T2["T-002 contract tests"] --> T3["T-003 shared steps out"]
  T3 --> T4["T-004 tree and handlers"]
  T4 --> T5["T-005 run tests"]
  T5 --> T6["T-006 docs"]
  T6 --> P3["P-3 etcli v0.3.0"]
  P3 --> T7["T-007 pin v0.3.0"]
```

T-001 and T-002 can run in parallel: they share no path. P-1, the
project-standards rule, blocks nothing; T-006 links to it once it is
merged.

### Shared paths that order the work

| Path | Tasks | Order |
|---|---|---|
| `native/main.zig` | T-003, T-004 | T-003 first. |
| `native/test_cli.py` | T-002, T-004 | T-002 first. |
| `extern/etcli-zig` | T-001, T-004, T-007 | In that order. |
| `build.zig` | T-001, T-005 | T-001 first. |
| `AGENTS.md`, `docs/` | T-006 | Only T-006. |

## Review

Reviewed by the author on 2026-12-09.

### Traceability

Checked by script over the five documents:

- **Requirements:** every PRD-R has a coverage row and is cited by a task:
  - PRD-R1 to PRD-R5 and PRD-R7 by T-004;
  - PRD-R6 by T-001;
  - PRD-R8 by T-006;
  - PRD-R9 by T-007.
- **Design:** every TS cites a PRD-R, and every TS is cited by a LAY row
  or a task.
- **Layout:** every LAY row cites a TS or a PRD-R, and every LAY is
  touched by a task (LAY-22 is this spec).
- **Checks:** every TEST-n belongs to a task, and TEST-C1 to TEST-C3 are
  common.
- **Task graph:** no task cites a missing ID, and the graph has no cycle.

### Plausible wrong implementations, and what catches them

| Example | Wrong implementation | Caught by |
|---|---|---|
| S-1 | A thin wrapper keeps `Options.parse` and feeds etcli's rest field to it. | TEST-1: the `Options` grep and the *Detect:* search. |
| S-2 | Parse errors fall through to the handler-error path and exit 1. | TEST-2 asserts 2 exactly. Today's tests only check non-zero, which is why T-002 comes first. |
| S-2 | `--status` is declared `.string`, so `--status bogus` reaches SQL. | TEST-7: today's invalid-status test, plus etcli's choice check. |
| S-2 | The `ledger` group is put on the root only, so a missing `--directory` passes parsing and fails later with exit 1. | TEST-2's missing-ledger case asserts 2. |
| S-3 | The version is written without `planar`, or without its newline. | TEST-3's exact `--version` output. |
| S-4 | Root flags are parsed only before the verb. | TEST-4's first command line. |
| S-5 | A file-scope `var ctx` is kept "for now". | TEST-8's `var` grep. |
| S-6 | Handler files without tests, relying on `test_cli.py`. | TEST-9's per-file count. |
| S-7 | `build.zig` takes etcli from a cache by URL, not from `extern/`. | TEST-10's second clone must fail, naming `extern/etcli-zig`. |
| S-9 | The pin is moved to `main` after the tag. | TEST-12's `--exact-match`. |

### Open at review

- **O-1:** empty positionals. Decided by the owner before T-004.
- **A-1:** the pin sequence: etcli's `main` until v0.3.0 is tagged.
  Confirm at review. A-2 is withdrawn.
- **P-1 and P-2 are separate work** in project-standards and etcli-zig.
  This spec lists them but doesn't specify them.
