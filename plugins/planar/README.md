# The planar plugin

Skills for Claude Code and Codex over the Planar work ledger's CLI. Each
skill runs only the public `planar` command line: it never opens the
database, a launcher or a hook.

## Skills

| Skill | Does |
|---|---|
| `/planar:orient` | Scans the tracked repositories for new commits, then shows active and blocked work items, their next steps, problems, unclaimed commits and drifting facts; changes no work item |
| `/planar:commit` | Records a commit the session just made and attributes it to a work item |
| `/planar:item` | Creates, updates and links work items, and marks them done or blocked |
| `/planar:handoff` | Reads a home's identity, writes a transfer packet, accepts one |
| `/planar:history` | Searches work items and events |

The skills arrive one change at a time; `skills/` lists those that exist.

## Setup

The skills need the Planar CLI and a ledger:

- `PLANAR_LEDGER`: a ledger directory or a database file. The CLI reads it
  as `--ledger` in every release from 0.1.0-native.7 on. When it is unset, a skill
  asks which ledger to use and runs nothing.
- `PLANAR_BIN`: the executable, when it is not `planar` on `PATH`.

Set both in the environment the host starts with. How a skill uses them is
in [references/cli.md](references/cli.md); what differs between hosts is in
[references/hosts.md](references/hosts.md).

## Install

From the repository root:

```sh
make install HOST=claude
make install HOST=codex
```

These change the host's configuration. To try a working copy in Claude Code
without installing it, run `claude --plugin-dir ./plugins/planar`.

## Tests

`make plugin-test` builds the CLI and runs the model-free tests in
[evals/ledger/](../../evals/ledger/): every CLI line in the skills and
references must parse, no file may name a private path or a lease command,
and the manifests and skills must keep their form.
