---
name: commit
description: "Planar plugin: right after the session makes a commit, reads its full hash, branch and subject from git, records it in the ledger with planar record-commit (a no-op when a hook or the ledger's scan already recorded it), then attributes it to this host's actor and attaches it to a work item with planar attribute, optionally setting the item's next step. Refuses a commit the session did not make. Use right after every commit, or when the operator asks to claim a commit, as /planar:commit."
---

# Claim a commit

Before acting, select the host. On Claude Code, read
`${CLAUDE_PLUGIN_ROOT}/references/hosts.md`. On Codex, use this discovered
installed skill file's directory and read `../../references/hosts.md` relative
to it. Follow that contract for all subsequent resource resolution. If the
file or a required capability is unavailable, stop and report it before the
affected action.

Implements PRD-R2 (claim a commit), TS-4 and TS-9 of proposal 0003 (P-55);
layout entry LAY-6.

Read `references/cli.md` (from the plugin root, as the host contract says)
in full first, and follow it exactly.

## Rules

- Claim a commit right after making it, before anything else: a session can
  end without warning, and a commit left unclaimed is attributed to no one.
- Claim only a commit this session made, named by its full hash. Never claim
  one because it is the latest, or because the ledger lists it as unclaimed.
- The actor is this host's name from the host contract: `claude` or
  `codex`. Never another.
- The only `git` commands this skill runs are the four reads in step 3.

## 1. Find the CLI and the ledger

Run the resolution block of `references/cli.md`. If no ledger is set, or the
CLI is missing, stop there as that reference says.

## 2. Know the work item

Use the work item the operator named, or the one this session is working
on. If there is none, ask which item the commit belongs to, or offer to
create one with `/planar:item`. Never pick one yourself.

## 3. Read the commit

In the repository where the commit was made:

```sh
git rev-parse --show-toplevel
git rev-parse HEAD
git branch --show-current
git log -1 --format=%s
```

These give the repository (`<REPO>`), the full hash (`<COMMIT>`), the branch
(`<BRANCH>`, empty on a detached head) and the subject (`<SUBJECT>`). If the
hash is not the commit this session just made, stop and say so.

## 4. Record it

Record the commit, whether or not a hook or the ledger's scan of tracked
repositories already did: recording the same commit again adds nothing. On a branch:

```sh
planar record-commit --repo <REPO> --commit <COMMIT> --branch <BRANCH> --subject <SUBJECT>
```

On a detached head, leave the branch out:

```sh
planar record-commit --repo <REPO> --commit <COMMIT> --subject <SUBJECT>
```

## 5. Attribute it

Attach it to the work item under this host's actor, with the item's next
step when the operator or the work makes one clear:

```sh
planar attribute <ITEM> <COMMIT> --repo <REPO> --actor <ACTOR> --next <STEP>
```

Otherwise without one:

```sh
planar attribute <ITEM> <COMMIT> --repo <REPO> --actor <ACTOR>
```

A failure is reported as `references/cli.md` says; a held item is left
alone.

## 6. Finish

Tell the operator the short hash, the work item it is attached to, and the
next step if one was set. The ledger is the only thing written: one commit
event, attributed and attached.
