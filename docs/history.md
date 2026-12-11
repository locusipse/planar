# History

## What Planar was

Planar began as a local command-line tool backed by a single SQLite database.
It is archived read-only (see [Acknowledgement](#acknowledgement)), and why
the spec plugin has no engine is recorded in ADR 0001.

## The spec and conductor plugins

This repository once shipped a spec plugin, under the name `planar`, and a
conductor plugin. Both were deprecated (ADR 0013) and then removed from the
default branch, with their evaluation workspace and formal models. Their last
versions are at the tags `planar-plugin-v0.1.0` and `conductor-v0.1.1`. The
`planar` name now belongs to the plugin over the work ledger.

## Acknowledgement

The original Planar, with its full history, source, design documents and
specifications, is preserved read-only at
[rdrsss/planar-archive](https://github.com/rdrsss/planar-archive). Much of
what is here was learned there. Its
[acknowledgements](https://github.com/rdrsss/planar-archive#acknowledgements)
thank the people who shaped it.
