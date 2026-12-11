---
name: orient
description: "Planar plugin: finds the CLI and the ledger, runs planar orient, and reports the active and blocked work items with their next steps, the problems and the unclaimed commits, changing nothing in the ledger. Use at the start of a session, or when the operator asks what is in flight or where the last session stopped, as /planar:orient."
---

# Orient on the ledger

Before acting, select the host. On Claude Code, read
`${CLAUDE_PLUGIN_ROOT}/references/hosts.md`. On Codex, use this discovered
installed skill file's directory and read `../../references/hosts.md` relative
to it. Follow that contract for all subsequent resource resolution. If the
file or a required capability is unavailable, stop and report it before the
affected action.

Implements PRD-R1 (orient), TS-3 and TS-9 of proposal 0003 (P-55); layout
entry LAY-5.

Read `references/cli.md` (from the plugin root, as the host contract says)
in full first, and follow it exactly.

## Rules

- This skill only reads. It runs no command that writes to the ledger.
- Report from the JSON the CLI prints, never from memory or an earlier
  session.

## 1. Find the CLI and the ledger

Run the resolution block of `references/cli.md`. If no ledger is set, or the
CLI is missing, stop there as that reference says.

## 2. Orient

Pull request states come from GitHub through `gh`. Leave them out with
`--offline` when the operator asks to, or when `gh auth status` fails:

```sh
planar orient
planar orient --offline
```

When the operator asks for more or fewer recent events, add `--events`:

```sh
planar orient --events <N>
```

## 3. Report

From the result:

- **Work items** (`work_items`): each active or blocked one with its ID,
  title, status and next step (`next_step`), and its pull requests.
- **Problems** (`problems`): each one as the CLI states it, such as a pull
  request merged under an item that is not done, or an item unchanged for
  days. Say when `pr_check` is false that pull request states were not
  checked.
- **Unclaimed commits** (`unclaimed_commits`): each with its repository,
  branch, short hash and subject. If any of them was made in this session,
  offer to claim it with `/planar:commit`; never claim one this session did
  not make.
- **Recent events** (`events`), only when the operator asked for them.

## 4. Finish

Nothing is written. Tell the operator the state above in a few lines, and
the next step of the item they are likely to resume, if one is clear from
the result; otherwise ask which item they are working on.
