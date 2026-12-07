# ADR 0005 — One Markdown core, packaged for Claude Code and Codex

**Status** · Accepted by the owner on 2026-12-07, recording a decision made on 2026-11-19 in commit `31fa8b7`

## Context

Planar runs on two hosts, Claude Code and Codex, which read different
manifests and differ in how they dispatch agents.

## Decision

- One set of skills, agents, profiles and references serves both hosts.
  Differences between hosts are stated once, in
  [references/hosts.md](../../plugins/planar/references/hosts.md).
- The plugin has two manifests, `plugins/planar/plugin.json` (the portable
  root manifest Codex reads) and `plugins/planar/.claude-plugin/plugin.json`.
  They carry the same name, version and description and are changed together.

## Consequences

- A change to the method is made once and reaches both hosts.
- What is verified differs per host; the status in
  [spec.md](../spec.md#status) keeps them apart.

## Source

- [architecture.md, "The short version"](../architecture.md#the-short-version)
  and ["The plugin"](../architecture.md#the-plugin).
- Commit `31fa8b7` (2026-11-19), which recorded the two-manifest rule.
