# Host contract

The plugin runs on Claude Code and on Codex from the same files. This is the
only place that says what differs between them.

| | Claude Code | Codex |
|---|---|---|
| Plugin root | `${CLAUDE_PLUGIN_ROOT}` | The directory two levels above the installed `SKILL.md` being run |
| References | `${CLAUDE_PLUGIN_ROOT}/references/<name>.md` | `../../references/<name>.md`, relative to that `SKILL.md` |
| Actor name in the ledger | `claude` | `codex` |

- The skills reach the CLI only through the shell. `PLANAR_LEDGER` and
  `PLANAR_BIN` come from the environment the host passes to the shell
  ([cli.md](cli.md)). That each host passes them is an assumption, checked
  by a live run on each host when the plugin was built.
- On any other host, or when the host cannot be told apart, stop before the
  first command and say so.
- The plugin has no agents, profiles or workflows; every skill runs in the
  session that invoked it.
