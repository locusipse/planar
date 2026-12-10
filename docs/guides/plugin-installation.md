# Installing the deprecated plugins

The spec plugin (`planar`) and the conductor plugin are deprecated
(ADR 0013): they serve only projects already under way.

## How the spec plugin works

The plugin stores specs as files and runs inside the host:

- Markdown specs are the source of truth;
- skills and agents carry the workflow;
- the same plugin package carries host instructions for Claude Code and Codex.

Where an engine would clearly have helped, that gap is recorded rather than
patched over, so that any future tooling has to show it is needed first.
The plugin's skills, agents and references under `plugins/planar/` describe
its commands, the method and its review roles.

## From the repository marketplace

To install from the repository marketplace in Claude Code, add the marketplace
and install its plugin:

```sh
claude plugin marketplace add rdrsss/planar
claude plugin install planar@planar
```

Restart Claude Code to load it. For local development, run
`claude --plugin-dir ./plugins/planar` from the repository root.

## From a local checkout

`make install-claude` adds this checkout as the marketplace and installs its
plugin; `make uninstall-claude` removes the plugin while retaining its data.
`make install-codex` and `make uninstall-codex` do the same for Codex. The
generic `make install` and `make uninstall` targets require `HOST=codex` or
`HOST=claude`. These targets change the selected host's user configuration;
they leave the marketplace registered on uninstall. A marketplace with the
same name may already be registered to another source; resolve that in the
host CLI before installation.

The plugins get no new features, so no further verification on Claude Code or
Codex is planned.
