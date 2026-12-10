# Planar spec

> **Deprecated (2026-12-09).** The spec and conductor plugins that ship
> beside the ledger are deprecated
> ([ADR 0013](adr/0013-deprecate-the-spec-and-conductor-plugins.md)), and
> the sections on them serve only projects already under way. New specs are written with
> [Forma](https://github.com/locusipse/forma), and loops run in Centurion.

This spec describes the work ledger and the spec plugin that ships alongside it. It states
the behaviour in short and links the documents that hold the detail of one
area. Those documents keep their names and stay in use; this one does not copy
them. How Planar is put together is in [architecture.md](architecture.md), and
why a build choice was made is in the [ADRs](adr/README.md).

## Local work ledger

Run `ledger/planar --directory DIR COMMAND` from the checkout. Add `--json`
before the command for machine-readable output. Use a private directory for
each ledger. The commands operate on one local SQLite database.

| Command | Result |
|---|---|
| `import FILE` | Load a complete workspace v1 export into an empty ledger. Repeating the same import preserves edits made since the first import. A partial or conflicting import rolls back. |
| `new TITLE --next STEP`, `update ID`, `list [--all]` | Track status, next steps, repository paths and PRs. Include completed items with `--all`. |
| `link ID TARGET --kind KIND`, `event SUMMARY [--item ID]` | Record a reference or a manual event. Events can stand on their own. |
| `orient [--offline] [--events N]` | Resume work with item state, recent events, attention flags and unclaimed commits. |
| `history [--item ID or --unattached] [--search TEXT]` | Look up work items, links, and event history, including completed items. |
| `setup-hooks --repo PATH [--dry-run]` | Enable or preview [durable commit capture](#commit-capture) for one repository. |
| `attach ID COMMIT --repo PATH`, `attribute ID [COMMIT] --repo PATH --actor NAME [--next STEP]` | Associate a recorded commit with work. Attribution also records its author and can set a next step in the same transaction. Omitting the commit selects the repository’s latest unclaimed one. |
| `export [--out FILE]` | Write a full workspace-compatible JSON snapshot with a dated default filename. |

### Standalone executable

For published macOS and Linux ARM64 builds, follow the [installation guide](../README.md#install-the-standalone-cli).
To build from source, use the latest stable Zig version pinned in [.zig-version](../.zig-version): run `git submodule update --init` once (etcli, the argument parser, is the `extern/etcli-zig` submodule), then `make native`. The host artifact is
`zig-out/native/planar`. For Linux ARM64 use
`make native TARGET=aarch64-linux-musl` and copy
`zig-out/aarch64-linux-musl/planar`. Each executable contains SQLite.
Use `planar --version` to identify the build. For schema upgrades, reversals and
SQLx compatibility, see [ledger migrations](../migrations/README.md).

The command line is parsed by [etcli](https://github.com/locusipse/etcli-zig)
from a declared command tree. Every command names its ledger with exactly one
of `--directory DIR` (the ledger is `DIR/ledger.db`) and `--database FILE`.
These two flags and `--json` may come before or after the command:
`planar new T --next n --directory .ledger` and
`planar --directory .ledger new T --next n` are the same. `planar --help`, and
`--help` after any command (`planar claim --help`), print help generated from
the tree; a bare `planar` or `planar migrate` prints help too. Exit codes:

| Code | When |
|---|---|
| 0 | The command succeeded, or help or the version was printed. |
| 2 | The command line is invalid: an unknown command or flag, a missing argument, or a broken rule such as `--item` with `--unattached`. One line on stderr starts `error: `. |
| 1 | The command failed, such as on an unknown work item or a claim held by someone else. Stderr says `error: planar: <ErrorName>`. |

`make native-test` checks the executable: formatting and lint, the Zig tests
(`zig build test`: a parse test in each handler file and run tests on a
temporary ledger), then `native/test_cli.py`, which compares it with the
Python CLI.

The native commands include `orient`, `list [--all]`, `history`, `export`,
`setup-hooks` and `capture-head`. History accepts the item, unattached and
literal search filters listed above. Exports use the workspace snapshot format.
Orientation accepts `--offline`, `--events N`, and the global `--json`.
Use a new private ledger directory or a consistent copy of an original
workspace v1 or marked v2 ledger. The binary can also create and update items, link documents, append events,
record and attribute commits, manage leases, set parent and dependency
relationships, and read the home UUID. Use the same options shown in the
local CLI sections below. Both CLIs support `import FILE` and `restore FILE --previous-home-offline`.
Either client can retry an import initiated by the other. Both clients can send and accept authority packets and replay
a handoff initiated by the other client. Both implementations can ingest the same JSON receipts.

Install the executable at a persistent path before installing the hook:

```sh
planar --directory "$ledger" setup-hooks --repo "$repo" --dry-run
planar --directory "$ledger" setup-hooks --repo "$repo"
planar --directory "$ledger" --json orient --offline
```

Setup installs a post-commit hook containing the absolute binary and ledger
paths. It preserves existing hook configuration and rejects a conflicting
post-commit hook. A commit publishes a receipt even while the database is
locked. Orientation ingests it idempotently. Git is required for capture;
online PR checks use an authenticated gh executable when available.

### Using an existing workspace database

Use `--database FILE` in place of `--directory DIR` to open a workspace v1
database in place. Quiesce legacy writers and retain a backup before
cutover. The first Planar transaction upgrades the database atomically,
preserving work item, event and link IDs. The old v1 CLI refuses the upgraded
database. New invocations must use Planar or the workspace compatibility
launcher. For integrations that already know a commit's immutable ID,
`record-commit --repo PATH --commit HASH --branch BRANCH --subject SUBJECT`
records it idempotently.

### Claiming work

Run `claim ID --holder NAME --seconds N` to take a lease. The result includes
its generation and UTC expiry. People and harnesses use the same explicit
lease duration (default 900 seconds). To renew, release or complete the work,
supply the holder and generation. The latter three commands accept a handoff
with `--note`. It becomes the next step and is recorded in history. Completing
a claim marks the work item done. At expiry another writer can claim it and
the generation advances.

All changes to a held item require `--holder NAME --generation N`, including
links, manual item events and commit attribution. Claim checks and writes
share a SQLite transaction. The holder name identifies a cooperating writer
within a private ledger. File access determines who may operate that ledger.
Exports include claim generations and dependency edges.

### Parts of a work item

A work item can be a milestone, a task or a smaller unit selected by its
writer. Use `part-of ID --parent PARENT` to group it under another item.
Use `--home UUID` for an external parent, or `part-of ID --clear` to remove
the relation. The part keeps its own claim. Orientation, history and exports
include its parent. Transferring the part carries a reference to its parent.

### Dependencies

Use `blocked-by ID TARGET` to declare a prerequisite. `dependencies ID`
returns direct and transitive dependencies. A local cycle is rejected.
`blocked-by ID TARGET --home NAME` records a reference to another ledger
without opening it. Each item can be claimed independently of its prerequisites.

### Moving authority between homes

Use `home` to read a ledger’s UUID. Run the same CLI on each machine where
work is held. Several authorized users of a host can invoke the CLI against
the same directory through their existing authenticated host access.
Keep the database on the machine that executes the CLI.

1. Read the destination UUID. At the source, run
   `transfer ID --to UUID --out packet.json`. Supply the holder and generation
   for a held item. This freezes the source entry and writes a private packet
   carrying that item's context. Its dependencies are references.
2. Deliver that file to the destination using a trusted channel. Only accept
   packets from trusted operators. There is no automatic publication or
   network listener.
3. Run `accept packet.json` at the destination. It returns the local item ID.
   A repeated accept returns the same ID. The destination advances the
   generation, and the item is available to claim there.

If delivery fails, repeat the source command for the same destination to
recover the packet. The old entry remains searchable in history. Returning
work uses a new transfer and produces a new local ID at the original home.
Always address a work item by its home and local ID.

An export of an identified home carries its identity, departure records and
accepted receipts. To recover it, take the previous writer offline and run
`restore FILE --previous-home-offline` in a fresh directory. Keep the old
home retired. For recovery after a transfer, use a backup that includes
the transfer and reconcile newer handoffs before enabling writes.

## Workspace ledger snapshots

The standalone reader in [ledger/snapshot.py](../ledger/snapshot.py) reads a
version-one workspace export with Python 3.12 or newer. It reports current
work with `orient` and lists all recorded work and events with `history`.
Scope history with `--item ID` or `--unattached`. Orientation checks PR
status through an authenticated GitHub CLI when available. Use `--offline`
for a local-only view. Both commands leave the snapshot intact.

## Commit capture

Configure one repository with `python3 ledger/capture.py setup-hooks --repo
PATH --directory DIR`. Add `--dry-run` to preview. The hook records a private
receipt in the selected ledger directory before the commit command returns.
Run `python3 ledger/capture.py commits --directory DIR` to ingest pending
receipts and print the recorded commits as JSON. Repeated ingestion preserves
one observation per repository and commit. A repository with existing active
hooks keeps its configuration. The ledger directory should be outside the
working tree.

## What the spec plugin does

Planar is a plugin for Claude Code and Codex for long-running, spec-driven
agent work. It moves the understanding of a piece of work out of one
conversation and into Markdown specs, then executes the work in small tasks.
Each task is done by a worker that sees only what the specs give it, checked
by someone other than the worker, and judged by a reviewer that did not write
it. Everything that must outlast a session (the specs, the task list and a
record for each task) is a Markdown file in the project's directory, by
default `~/.planar/projects/<project>/`.

There is no engine binary, no database and no compiled format
([ADR 0001](adr/0001-no-engine-markdown-is-the-source-of-truth.md)). Where a
step would have been safer, faster or simpler with one, the gap is recorded
with its evidence instead of building the tool.

## Status

**Status (2026-12-07).** The plugin contains the skills, agents, profiles,
references and workflow this spec describes. This section is the one place
that says what has been verified; the evidence is in
[evals/planar/README.md](../evals/planar/README.md#case-and-experiment-status),
"Case and experiment status" and
["Cross-host handoff"](../evals/planar/README.md#cross-host-handoff).

### Claude Code

The Claude scenarios have passed in the checks of the tasks that own them: the
skill-mode loop under `minimal`; the planner, mapper, worker ladder, two
reviewers and the hand-back to the operator under `basic`; autonomy with the
decider; parallel rounds, including tasks held back for overlapping files and
a stray change that is recorded and removed; workflow mode producing the same
files as skill mode, under `minimal` and `basic`; a workflow-mode run stopped
after a step and continued in skill mode; and the fall-back to skill mode when
workflows are disabled.

On Claude Code the dedicated route is off. The interactive CLI returns from
every subagent dispatch at once, so the
[run skill](../plugins/planar/skills/run/SKILL.md) refuses a skill-mode run
whose profile sets `driver: orchestrator` (the shipped `basic` and
`basic-parallel` included) until a later amendment verifies how an
orchestrator waits there. A `driver: session` profile, such as the shipped
`minimal`, runs.

### Codex

For Codex, `plugins/planar/plugin.json` is the portable root manifest alongside
the Claude manifest; both package the same skills, agents, profiles and
references. With codex-cli 0.169.0, the actual repository `make install
HOST=codex` and `make uninstall HOST=codex` targets passed in a disposable
Codex home: the enabled package's complete inventory matched the candidate,
and removal left no installed plugin or package cache. This CLI accepted the
repository marketplace without a separate Codex marketplace descriptor.
On Codex CLI 0.169.0, Planar verified marketplace installation and explicit
invocation of the installed `planar:run` skill. The skill read its bundled host
and profile references in an isolated `PLANAR_HOME`. The tested container had
no mounts, and the inspected host project paths remained unchanged.

A separate tracked-file scratch task verified the serial minimal sequence
through the retained approval and task tick. A pinned worker made the change,
the driver recorded and ran the independent check, and a separate pinned
reviewer used fresh context. The launcher reported an error after the
bookkeeping command, so clean parent-turn completion remains unverified.

The separate installed-role smoke verified a bundled worker and its artifact
in a local Codex container. Its original online grade was incomplete. An
independent versioned offline check of the exact retained bytes accepted the
Codex capability row.

A fresh installed Codex session resumed a restored scratch candidate with a
completed worker. It ran the next required check from durable project evidence
and preserved the change, worker history and approval state. A separate
read-only session read the complete selected packet, confirmed the retained
check applied and identified review as the next stage. The restored candidate
kept the original commit, product bytes and task history, and the selected
worker packet stayed unread in the resuming session.

Richer Codex profiles, autonomy and workflow mode remain deferred for Codex.

On Codex, a `driver: orchestrator` profile with the minimal topology runs its
rounds through a dedicated orchestrator, so the chat stays free for the
operator while a round runs. This is built on the verified surface only: the
terminal Codex app (`codex` in a terminal, codex-tui) attached to the shared
Codex app-server daemon, codex-cli 0.172.0 or newer, with v2 child agents.
Steering is a stop request or a drafted amendment, applied at a stopped
boundary. Other surfaces are refused, including a standalone terminal `codex`,
and `driver: session` is the opt-out. The route's own acceptance is its live
checks, still pending; the shipped `minimal` profile stays session driven. See
the [host contract](../plugins/planar/references/hosts.md) for scope and limits
([ADR 0007](adr/0007-dedicated-orchestrator-route.md)).

### Across hosts

Four bounded live cross-host handoff rows are accepted in the evaluation
harness, in both directions (deliberate stop and SIGKILL), one credited
execution each. T-046 closes Part B and Part C's four cross-host
handoff rows (Claude to Codex and Codex to Claude; deliberate stop and
SIGKILL), with the TS-25.2 host-transition proof and the local TS-25.5 report.
Open: full cross-vendor TEST-S71 acceptance, deferred under TS-25.5; the
Claude-to-Codex reviewer-verdict cell, which belongs to T-057 and is not shown;
multi-session behavior, which is not claimed. The facts and limits are in
`evals/planar/README.md`, "Cross-host handoff".

### Still pending

Automatic Codex skill activation, complete plaintext role-prompt delivery, and
an acceptance run of the final checks over all tasks.

## Commands

The skills are the commands the operator runs:

- **`/planar:project`** starts a project, or reports the policy, profile and
  next task of an existing one.
- **`/planar:draft`** drafts or revises the specs, one at a time, and records
  answers to open questions.
- **`/planar:check`** runs the ID, citation and traceability check on the
  spec set.
- **`/planar:review`** has the spec set reviewed and takes the operator's
  approval, including for amendments.
- **`/planar:run`** executes an approved project's tasks in rounds and resumes
  an interrupted run.
- **`/planar:gap`** records a step that would have been safer, faster or
  simpler with an engine, a database or a compiled format.
- **`/planar:replicate`** copies a project's files into its repository when
  replication is on; the run and review skills call it.
- **`/planar:amend`** captures a discovery or change request and coordinates
  its propagation through the existing routes.
- **`/planar:introspect`** audits a span of session logs against the plugin's
  contracts with process auditors and reports findings with proposed routes;
  it changes nothing.

Each skill's own contract is its `SKILL.md` under
[plugins/planar/skills/](../plugins/planar/skills/).

## The method

The method has two phases, set out step by step in
[methodology.md](methodology.md), the specialized document for how work is
done with Planar:

1. **Specs.** Name the project, gather context into `context.md`, draft five
   specs (PRD, tech spec, layout, testing spec, tasks) with stable section
   IDs and a cited source for every factual claim, check IDs, citations and
   traceability, have the set reviewed by spec reviewers, and take the
   operator's approval. Execution does not start without both approvals
   ([methodology.md, "Phase 1: specs"](methodology.md#phase-1-specs)).
2. **Execution.** Take the tasks in order, one round at a time: render a
   worker packet, have the worker implement, run the checks independently,
   render a reviewer packet, and have the reviewers judge. An approved task is
   ticked and, under the default policy, committed in the project's worktree
   ([methodology.md, "Phase 2: execution"](methodology.md#phase-2-execution)).

No role approves its own work: whoever drives the loop does not review, the
worker does not approve, and no reviewer makes the fixes it asks for. The
roles are listed in [methodology.md, "Roles"](methodology.md#roles), and the
agents and their bindings in [architecture.md, "Agents"](architecture.md#agents).

The rest of the behaviour is in methodology.md too: dependency graphs, stopping
and resuming, changing a spec after approval, autonomous runs, skill mode and
workflow mode, replication, resource lifecycle, progress and stops, process
introspection, the gap log, packet preflight and complete evidence, and
discoveries and propagation.

## Amendments, introspection and review roles

Discovery and operator change requests can be coordinated with
`/planar:amend`. It records the evidence and impact, routes changes through
existing draft, check and review procedures, and tracks downstream work and
remaining verification. Existing execution and approval gates still apply
([references/amendments.md](../plugins/planar/references/amendments.md)).

`/planar:introspect` audits a span of a project's agent session logs against
the plugin's own contracts, not the work product. It reports each finding with
its evidence, cost and a proposed route, and changes nothing; the operator
chooses what to act on. One reviewed digest helper ships for it, the recorded,
scoped exception to the no-engine rule
([ADR 0002](adr/0002-three-scoped-scripts.md)). Digests stay local and
redacted.

Two further roles judge evidence outside the task loop, each on its own profile
binding. The `gate-reviewer` reviews an eval gate or a release before a live run
or a publication, and says both whether the run is safe to start and whether it
would pass, replaying retained evidence first. It also holds a task's design
gate, a review of the plan before implementation, when the task or the operator
asks for one. The `auditor` audits records, evidence or a finished run against
the plugin's contracts. Each writes one report under `reviews/`. The roles are
shipped but have not yet been dispatched in a live run, and on Claude Code they
need the plugin reinstalled and the session restarted before their first
dispatch.

## Specialized documents

Each of these holds the detail of one area and is the single definition of
its format or rule. Skills and agents read them.

| Area | Document |
|---|---|
| How work is done: phases, roles, gates, stops, amendments, modes, introspection, the gap log | [methodology.md](methodology.md) |
| The five specs, their sections and IDs | [specs](../plugins/planar/references/specs.md), [conventions](../plugins/planar/references/conventions.md) |
| Spec review: focuses and lenses | [spec-review](../plugins/planar/references/spec-review.md) |
| The project directory and `project.yaml` | [project](../plugins/planar/references/project.md) |
| Settings, policies and profiles | [settings](../plugins/planar/references/settings.md), [profiles](../plugins/planar/references/profiles.md) |
| The task list | [tasks](../plugins/planar/references/tasks.md) |
| The execution loop and its dispatch templates | [loop](../plugins/planar/references/loop.md) |
| Plans and symbol maps | [plans](../plugins/planar/references/plans.md) |
| Packets | [packets](../plugins/planar/references/packets.md) |
| The task record and its states | [task-record](../plugins/planar/references/task-record.md) |
| Escalation and the operator's decisions | [escalation](../plugins/planar/references/escalation.md) |
| Discoveries and amendments | [amendments](../plugins/planar/references/amendments.md) |
| Resource lifecycle, progress and stops | [lifecycle](../plugins/planar/references/lifecycle.md) |
| What differs between Claude Code and Codex | [hosts](../plugins/planar/references/hosts.md) |
| The conductor | [conductor README](../plugins/conductor/README.md) and its [references](../plugins/conductor/references/) |
| What an eval grade measures | [docs/evals/measurements.md](evals/measurements.md) |

## Hosts

Planar runs on Claude Code and on Codex, from one Markdown core
([ADR 0005](adr/0005-one-core-two-manifests.md)). Each skill selects the host
before acting. When a required role file, fresh context, instruction delivery,
restriction, pin, effort or capability of the host cannot be honoured, the
skill refuses the profile or stops before dispatch, and never silently
substitutes or upgrades. On Codex, a `driver: orchestrator` profile with the
minimal topology runs its rounds through a dedicated orchestrator on the
verified surface only
([ADR 0007](adr/0007-dedicated-orchestrator-route.md)); richer Codex profiles,
autonomy and workflow mode remain deferred for Codex. Workflow mode is
Claude-only ([ADR 0006](adr/0006-skill-mode-and-workflow-mode.md)). No other
harness is supported. What has been verified on each host is under
[Status](#status); the host contract is
[references/hosts.md](../plugins/planar/references/hosts.md).

## The conductor

The conductor, a separate plugin in this repository, starts Planar runs in
host sessions through impulsor, follows each run by reading the files Planar
already writes, and answers for the operator within a stated authority line.
Planar never calls it and keeps working without it
([ADR 0008](adr/0008-the-conductor-is-a-separate-plugin.md)). Its behaviour is
in [plugins/conductor/README.md](../plugins/conductor/README.md) and its
references: [authority](../plugins/conductor/references/authority.md),
[orchestrations](../plugins/conductor/references/orchestrations.md),
[state](../plugins/conductor/references/state.md),
[triage](../plugins/conductor/references/triage.md) and
[impulsor](../plugins/conductor/references/impulsor.md).

## Verification

- The evaluation harness, its cases and what a grade measures:
  [docs/evals/README.md](evals/README.md) and
  [docs/evals/measurements.md](evals/measurements.md).
- Commands, gates and recovery for the evals workspace:
  [evals/README.md](../evals/README.md). Live runs need authorization and an
  independent gate ([ADR 0010](adr/0010-live-evals-behind-a-gate.md)).
- TLA+ models of the dedicated route, the spec gate and the task lifecycle,
  with their TLC results: [docs/formal/README.md](formal/README.md). They are
  a spike, not a standing check.

## Where the working specs live

Planar's own working spec set, a five-spec Planar project, is at
`~/.planar/projects/planar/`, outside this repository
([ADR 0003](adr/0003-project-files-live-outside-the-repository.md)). Its IDs
(`PRD-R…`, `TS-…`, `LAY-…`, `TEST-…`, `T-…`) are the ones the references and
this spec cite. Nothing from it is replicated here, so a clone cannot resolve
those IDs.

## Keeping this true

This spec, [architecture.md](architecture.md) and [methodology.md](methodology.md)
describe the system as it is. A change to what Planar does is not finished
until they say the same thing.
