# ADR 0013 — Deprecate the spec and conductor plugins

**Status** · Accepted

## Context

This repository ships the work ledger and, beside it, two plugins from
before the product split: the `planar` spec plugin (specs, tasks, gates
and the execution loop, with `/planar:project`, `/planar:draft`,
`/planar:run` and the rest) and the `conductor` plugin, which starts and
follows Planar runs through impulsor.

The products have moved on. On 2026-12-05 orchestration moved to
Centurion; on 2026-12-07 the spec side became its own product, Forma,
which ships the spec shapes, the Baseline shape among them, adapted from
this plugin's method. Planar is the ledger only. The two plugins stayed
installable "for existing projects", so an agent could still start new
spec or orchestration work with them: on 2026-12-09 a workspace session
routed the refactor of Planar's CLI to `/planar:project`.

## Decision

The `planar` and `conductor` plugins are deprecated. Planar drives no spec
and no orchestration. New specs are written with Forma; loops run in
Centurion.

- The marketplace catalog, the conductor's manifest and skills, and this
  repository's guide, README, spec, architecture and methodology say so
  first. The conductor goes to 0.1.1, so an installed copy shows it.
- The `planar` plugin's own files under `plugins/planar/` do not change:
  the frozen eval cases record their exact inventory
  ([ADR 0010](0010-live-evals-behind-a-gate.md)), and changing them would
  mean freezing new evidence for a plugin that is going away. Its skills
  therefore still list as they did; the workspace guide tells agents not to
  start new work with them.
- Projects and runs already under way with the plugins may finish with
  them. No new skill, agent, profile, loop or feature is added to either
  plugin; a fix lands only when a project under way needs it.
- Once the runs under way finish, the plugins are uninstalled from the
  owner's hosts, their last version is tagged, and they leave the default
  branch, with the eval cases that pin their files. The comparison with
  Centurion, once Centurion has built the same feature, installs the old
  plugin from that tag (owner, 2026-12-09). The `planar` plugin name then
  carries the ledger's agent skills.

ADRs 0001 to 0010 describe the plugins and stay as they are until then.

## Consequences

Agents see the deprecation in the catalog, the conductor's skills and the
guides, but not in the `planar` plugin's own skill list, which keeps its
frozen files until removal; the guides carry that part. Work already under way, such as
this repository's own spec set in `~/.planar/projects/planar/`, keeps
working. Two ways to write specs remain installed until the plugins are
removed, and each project under way must be finished or moved to Forma
first.

## Source

The owner's decision of 2026-12-09, in a workspace session, recorded in the
[Planar PRD](https://github.com/locusipse/products/blob/main/planar/prd.md#background)
and the [Forma PRD](https://github.com/locusipse/products/blob/main/forma/prd.md#what-changes-in-the-planar-repository).
Related: [ADR 0008](0008-the-conductor-is-a-separate-plugin.md),
[ADR 0011](0011-independent-work-ledger.md).
