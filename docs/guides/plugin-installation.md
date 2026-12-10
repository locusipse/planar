# Installing the deprecated plugins

The spec plugin (`planar`) and the conductor plugin are deprecated
([ADR 0013](https://github.com/locusipse/products/blob/main/planar/adrs/planar-0013-deprecate-the-spec-and-conductor-plugins.md)): they
serve only projects already under way. Write new specs with
[Forma](https://github.com/locusipse/forma); loops run in Centurion.

## How the spec plugin works

The plugin stores specs as files and runs inside the host:

- Markdown specs are the source of truth;
- skills and agents carry the workflow;
- the same plugin package carries host instructions for Claude Code and Codex.

Where an engine would clearly have helped, that gap is recorded rather than
patched over, so that any future tooling has to show it is needed first.
What the plugin does, its commands, the method and its review roles are in the
[spec](https://github.com/locusipse/products/blob/main/planar/specs/spec.md).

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

What has been verified on Claude Code and on Codex, and what is still
pending, is in the spec's [Status](https://github.com/locusipse/products/blob/main/planar/specs/spec.md#status).
