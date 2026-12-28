# Settings

`planar config` lists, sets and checks what a person can set for Planar on one
machine. It needs no other program and opens no ledger. The output described
here is a contract: other programs read it, and `tests/cli/test_config.py`
pins it.

## Commands

| Command | What it does |
|---|---|
| `planar config list [--json]` | Every setting, its value and where that is set |
| `planar config set <name> <value>` | Checks the value, then writes it |
| `planar config check [--json]` | Checks every value of the file and of the environment |

| Exit code | Meaning |
|---|---|
| 0 | Done |
| 1 | A value is refused, `check` found a problem, a change was not agreed, or the file cannot be used. Nothing was changed |
| 2 | Bad usage: the command line is invalid |
| 4 | The setting widens what a run may do and there is no person at a terminal. Nothing was changed |

A `planar` without `config` exits 2. As the registry commands do, `config`
refuses `--ledger`, `--directory` and `--database`: set `PLANAR_HOME` for
another home.

## Settings

| Name | Kind | Default | Allowed | Overridden by | Widens |
|---|---|---|---|---|---|
| `explorer` | program | [looked for](registry.md#the-web-page) | an absolute path of a program | `PLANAR_EXPLORER` | yes |

`PLANAR_EXPLORER` may also name a program on `PATH`; the file takes an absolute
path only.

## Widening

A setting that widens what a run may do, here a program Planar runs, is set
only by a person at a terminal, who types `yes`. Without a terminal, as for a
script or an agent, `set` stops and prints the command for the person to run.
An environment variable is not gated.

## The file

The settings are in `config.toml` of [Planar's home](registry.md#the-home):

```toml
explorer = "/opt/planar-explorer/bin/planar-explorer"
```

It may be edited by hand: it holds tables, keys, strings, numbers and comments.
Multi-line strings are not read. `set` rewrites the one value, and keeps the
comments and the keys it does not know. To return a setting to its default,
remove its line. A value that is not allowed stops `planar explorer`.

## The documents

`list --json`:

| Field | Meaning |
|---|---|
| `format` | `config.v1` |
| `file` | The settings file, which need not exist |
| `settings` | One object for each setting |

A setting holds `name`, `kind` (`program`, `money`, `integer` or `choice`),
`default`, `value` (both strings; `""` is no value), `source` (`default`,
`file` or `env`), `env` (the overriding variable, `""` when there is none),
`allowed` (`choices`, or `min` and `max`, or a `note` in words) and `widens`
(a boolean).

`check --json` holds `format`, `file`, `problems` (each with `name`, `source`
and `problem`) and `unknown`, the keys of the file that are no setting.

A new field may be added under `config.v1`. A field that changes or goes takes
another `format`.
