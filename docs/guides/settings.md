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
| `planar config unset <name>` | Returns a setting to its default by removing its line, a comment on that line too, and shows the line; the rest of the file stays. What the file does not set is said so, with exit 0 |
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

What installs Planar may name the page of that install in
`PLANAR_INSTALLED_EXPLORER`. It stands below the file and above the search
beside `planar` and on `PATH`, so an `explorer` setting of yours holds in an
install. `PLANAR_EXPLORER`, which you set yourself, wins over both. `list`
shows such a value with the source `installed`. `check` reports one that names
no program only when neither the file nor `PLANAR_EXPLORER` stands above it.

`PLANAR_EXPLORER` may also name a program on `PATH`; the file takes an absolute
path only.

## Widening

`config set` and `config unset` change a setting that widens what a run may do, here a program
Planar runs, only when a person at a terminal types `yes`. Without a terminal,
as for a script or an agent, they stop and print the command for the person to
run. Unsetting what is not set needs nobody. Only these two are gated: an environment variable and an edit of the file
are not.

## The file

The settings are in `config.toml` of [Planar's home](registry.md#the-home):

```toml
explorer = "/opt/planar-explorer/bin/planar-explorer"
```

It may be edited by hand. It takes a part of TOML, one line at a time:
`[table]` lines, `key = value` lines and comments. A key is letters, digits,
`_` and `-`, with dots between parts, and a value is a string on one line, a
decimal number, `true` or `false`. Anything else, such as an array, an inline
or quoted table, a multi-line string or a key written twice, is refused with
the file and the line: nothing is then read from the file or written to it.
`set` rewrites the one value and keeps the comments and the keys it does not
know; of two at once, the second waits for the first. A `config.toml` that is a
link is written where it leads, and a link that leads nowhere is refused. To
return a setting to its default, use `config unset` or remove its line.

A value that is not allowed, or a line that is not read, stops
`planar explorer`.

## The documents

`list --json`:

| Field | Meaning |
|---|---|
| `format` | `config.v1` |
| `file` | The settings file, which need not exist |
| `settings` | One object for each setting |

A setting holds `name`, `kind` (`program`, `money`, `integer` or `choice`),
`default`, `value` (both strings; `""` is no value), `source` (`default`,
`installed`, `file` or `env`), `env` (the overriding variable, `""` when there
is none), `installed_env` (the variable of an installed default, only where
there is one),
`allowed` (`choices`, or `min` and `max`, or a `note` in words) and `widens`
(a boolean).

`check --json` holds `format`, `file`, `problems` (each with `name`, `source`
and `problem`) and `unknown`, the keys of the file that are no setting.

A new field may be added under `config.v1`. A field that changes or goes takes
another `format`.
