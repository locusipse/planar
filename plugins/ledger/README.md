# The ledger plugin

Skills for Claude Code and Codex over the Planar work ledger's CLI. Each
skill runs only the public `planar` command line: it never opens the
database, a launcher or a hook.

The plugin is named `ledger` while the deprecated `planar` plugin is still in
this repository. When that plugin leaves, this one moves to `plugins/planar/`
and takes the name `planar`.

## Skills

| Skill | Does |
|---|---|
| `/ledger:orient` | Shows active and blocked work items, their next steps, problems and unclaimed commits |
| `/ledger:commit` | Records a commit the session just made and attributes it to a work item |
| `/ledger:item` | Creates, updates and links work items, and marks them done or blocked |
| `/ledger:handoff` | Reads a home's identity, writes a transfer packet, accepts one |
| `/ledger:history` | Searches work items and events |

The skills arrive one change at a time; `skills/` lists those that exist.

## Setup

The skills need the Planar CLI and a ledger:

- `PLANAR_LEDGER`: a ledger directory or a database file. The CLI reads it
  as `--ledger`; releases up to 0.1.0-native.6 do not. When it is unset, a skill
  asks which ledger to use and runs nothing.
- `PLANAR_BIN`: the executable, when it is not `planar` on `PATH`.

Set both in the environment the host starts with. How a skill uses them is
in [references/cli.md](references/cli.md); what differs between hosts is in
[references/hosts.md](references/hosts.md).

## Install

From the repository root:

```sh
make install HOST=claude PLUGIN=ledger
make install HOST=codex PLUGIN=ledger
```

These change the host's configuration. To try a working copy in Claude Code
without installing it, run `claude --plugin-dir ./plugins/ledger`.

## Tests

`make plugin-test` builds the CLI and runs the model-free tests in
[evals/ledger/](../../evals/ledger/): every CLI line in the skills and
references must parse, no file may name a private path or a lease command,
and the manifests and skills must keep their form.
