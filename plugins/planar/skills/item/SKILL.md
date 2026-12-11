---
name: item
description: "Planar plugin: creates a work item with its next step, updates its title, status, next step, repositories and pull requests, links a document, pull request or other target to it, marks it done or blocked, and lists work items, through planar new, update, link and list. Reports a work item held under a lease and leaves it alone. Use when work starts, its next step or status changes, or the operator asks to track, link, block or close a work item, as /planar:item."
---

# Track a work item

Before acting, select the host. On Claude Code, read
`${CLAUDE_PLUGIN_ROOT}/references/hosts.md`. On Codex, use this discovered
installed skill file's directory and read `../../references/hosts.md` relative
to it. Follow that contract for all subsequent resource resolution. If the
file or a required capability is unavailable, stop and report it before the
affected action.

Implements PRD-R3 (track work items), PRD-R10 (held items), TS-5 and TS-9
of proposal 0003 (P-55); layout entry LAY-7.

Read `references/cli.md` (from the plugin root, as the host contract says)
in full first, and follow it exactly.

## Rules

- Mark an item `done` or `blocked` as soon as that is true, not at the end
  of the session.
- A next step says what the next person does first, in a few words.
- Change only the item the operator named or this session is working on.
  When unsure which, list the items and ask.
- An update replaces the item's fields in place; the ledger keeps no record
  of the earlier value. Say so before replacing a title or next step the
  operator did not ask to change.

## 1. Find the CLI and the ledger

Run the resolution block of `references/cli.md`. If no ledger is set, or the
CLI is missing, stop there as that reference says.

## 2. Do what was asked

- **Create** an item. The result is its new ID; report it:

  ```sh
  planar new <TITLE> --next <STEP>
  ```

  With the repositories it touches and its pull requests, each flag once per
  value:

  ```sh
  planar new <TITLE> --next <STEP> --repo <REPO> --pr <URL>
  ```

- **Change its next step**, or its status with a next step (`active`,
  `blocked` or `done`):

  ```sh
  planar update <ITEM> --next <STEP>
  planar update <ITEM> --status <STATUS> --next <STEP>
  ```

- **Close** it:

  ```sh
  planar update <ITEM> --status done
  ```

- **Rename** it, or add a repository or pull request:

  ```sh
  planar update <ITEM> --title <TITLE>
  planar update <ITEM> --repo <REPO> --pr <URL>
  ```

- **Link** a target: an ADR, a document, an inbox item, a pull request, or
  other (`adr`, `doc`, `inbox`, `pr`, `other`):

  ```sh
  planar link <ITEM> <TARGET> --kind <KIND>
  ```

- **List** the items in flight, or all of them with the finished ones:

  ```sh
  planar list
  planar list --all
  ```

An item held under a lease refuses changes with `ClaimMismatch`. Report its
holder as `references/cli.md` says, and change nothing.

## 3. Finish

Tell the operator what changed: the item's ID, and its status and next step
as the result shows them. The ledger is the only thing written.
