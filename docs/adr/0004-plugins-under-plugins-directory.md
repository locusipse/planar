# ADR 0004 — Each plugin under `plugins/<name>/`, the catalog at the root

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-11-15 in commit `dfde8d4`

## Context

The repository holds more than one installable plugin (Planar and the
conductor) and the documents, evals and guidance that are not part of any
installed package.

## Decision

- Each installable plugin has its own directory under `plugins/<name>/`, with
  its own manifest namespace. Planar's is `plugins/planar/`, namespace
  `planar`.
- A plugin's manifests, skills, agents, references, profiles, workflows and
  examples stay inside its directory.
- The marketplace catalog, `.claude-plugin/marketplace.json`, is at the
  repository root and points to `./plugins/planar` and `./plugins/conductor`.
- The README, repository guidance, licence, `docs/` and `evals/` stay at the
  repository root, outside every installed package.

## Consequences

- An installed plugin carries only its own files.
- A new plugin is a new directory and a new catalog entry, with no change to
  the others.

## Source

- `AGENTS.md`, "Repository layout"; `README.md`, "Repository layout";
  [architecture.md, "The plugin"](../architecture.md#the-plugin).
- Commit `dfde8d4` (2026-11-15), which moved the plugin to `plugins/planar/`.
