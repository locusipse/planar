---
name: history
description: "Planar plugin: finds the CLI and the ledger, runs planar history for one work item, for events attached to none, or for a search term, and reports the matching items and events with their IDs, times and actors, changing nothing in the ledger. Use when the operator asks what happened to a work item, when something was done, or to search earlier work, as /planar:history."
---

# Search the ledger's history

Before acting, select the host. On Claude Code, read
`${CLAUDE_PLUGIN_ROOT}/references/hosts.md`. On Codex, use this discovered
installed skill file's directory and read `../../references/hosts.md` relative
to it. Follow that contract for all subsequent resource resolution. If the
file or a required capability is unavailable, stop and report it before the
affected action.

Implements PRD-R5 (search history), TS-7 and TS-9 of proposal 0003 (P-55);
layout entry LAY-9.

Read `references/cli.md` (from the plugin root, as the host contract says)
in full first, and follow it exactly.

## Rules

- This skill only reads. It runs no command that writes to the ledger.
- `--item` and `--unattached` never go together.
- The search ignores case, including in letters outside ASCII, but not
  accents: `migracion` does not find `migración`. When a search finds
  nothing and the term could carry accents, say so and offer to search with
  them.

## 1. Find the CLI and the ledger

Run the resolution block of `references/cli.md`. If no ledger is set, or the
CLI is missing, stop there as that reference says.

## 2. Choose the scope

From what the operator asked:

- One work item, by its ID:

  ```sh
  planar history --item <ITEM>
  ```

- Events attached to no work item, such as commits nobody claimed:

  ```sh
  planar history --unattached
  ```

- Records that contain a term, in every item and event, or within one item:

  ```sh
  planar history --search <TEXT>
  planar history --item <ITEM> --search <TEXT>
  ```

- Everything, when the operator asks for the whole history:

  ```sh
  planar history
  ```

## 3. Report

From the result's `work_items` and `events`: each matching item with its ID,
title, status and next step, and each event with its time, actor, work item,
and its repository, branch and short hash when it is a commit. List events
newest first, as the CLI returns them. Say how many there are, and when there
are many, show the most recent and offer the rest.

## 4. Finish

Nothing is written. Tell the operator what was found, or that nothing was.
