# Changelog

What changed in each release of Planar, newest first.

## Unreleased

- `planar --version` prints 0.2.1. No command changes since v0.2.0.

## v0.2.0 (2026-12-28)

- `make dist` writes `dist/THIRD-PARTY-NOTICES.txt`, the licences of the
  third-party code in `planar`.
- Add `planar config list`, `set`, `unset` and `check`
  ([the guide](docs/guides/settings.md)). The `explorer` setting names the web
  page's program. `config set` and `config unset` change a setting that widens
  what a run may do only when a person at a terminal agrees. What installs
  Planar names its page in `PLANAR_INSTALLED_EXPLORER`, which the setting
  overrides.
- Add a home directory, `PLANAR_HOME` or `~/.planar`. A ledger command that
  names no ledger uses the database there, where it used to be refused.
  Naming two ledgers is still refused; the message now says
  `mutually_exclusive`.
- Add the registry of projects in the home: `which`, `project` and
  `workspace` ([the guide](docs/guides/registry.md)). It holds folders,
  repository paths, links between projects and workspaces.
- Add `planar map`, a terminal screen of the projects, their links and the work
  in flight, which opens a project in Forma when `forma` is on `PATH`
  ([the guide](docs/guides/registry.md#the-map)). It only reads, and with
  `--json` prints the whole map for programs. It brings the
  dependency `etui-go` and what that needs, vendored with their licences.
- Add `planar explorer`, which opens the web page over the map by running the
  separate program `planar-explorer`
  ([the guide](docs/guides/registry.md#the-web-page)).
- A new migration adds the registry's tables to every ledger the program opens.
  Releases up to 0.1.0-native.11 then refuse that file as `UnknownMigration`;
  `planar migrate down`, run once, makes it readable to them again.
- Planar is now written in Go. The Zig program, the Python CLI in `ledger/`
  and the `extern/etcli-zig` submodule are removed. A source build needs only
  Go: `make build` writes `go-out/planar`, and `make dist` writes the release
  files.
- Add builds for x86-64: `planar-x86_64-macos` and
  `planar-x86_64-linux-musl`, beside the ARM64 files, which keep their names.
- Ledgers, exports, transfer packets, pending hook
  receipts and hooks installed by the earlier executable keep working when the
  executable is replaced in place.
- One known difference: started with standard output closed (`>&-`), the
  program succeeds where the earlier executable failed with `WriteFailed`.
- A hook installed by the Python CLI's `setup-hooks` runs a script in
  `ledger/`, so it no longer records anything. In that repository, run
  `git config --unset core.hooksPath`, then `planar setup-hooks` again.

## v0.1.0-native.11 (2026-12-16)

- Scan the tracked repositories in parallel (#66). `sync` and the scan at the
  start of `orient` run the Git processes of up to 8 repositories at once
  instead of one repository after another; the ledger is still written one
  repository at a time, in the order they are tracked, so what is recorded and
  its order do not change. A repository whose Git fails is still reported on
  its own and does not stop the others.

## v0.1.0-native.10 (2026-12-15)

- Make the scan cheap (#64). A repository whose branch heads did not move
  since the previous scan costs one Git process, the read of its branch heads
  (it cost two); a repository that moved costs three however many branches
  moved (the heads, the worktrees, one `git log` of every moved branch), where
  it cost one `git log` per moved branch. `sync --repo PATH` no longer asks Git
  for the clone when PATH is a tracked clone. Add `orient --no-scan`, which
  skips the scan for a caller that has just run `sync` and still ingests
  pending hook receipts.

## v0.1.0-native.9 (2026-12-15)

- The ledger reads Git itself (#62). `repo add`, `repo remove` and `repo
  list` choose the repositories to track; `sync [--repo PATH]` and the start
  of every `orient` (also `--offline`) scan them and record the commits on
  local branches that moved since the previous scan, with branch, subject,
  commit time and the worktree that has the branch checked out. `repo add`
  notes the branch heads as the baseline and records nothing; merge commits
  made by GitHub (committer `noreply@github.com`, more than one parent) are
  skipped, while a one-parent commit by that committer is recorded; a commit is recorded once per clone, so one a
  scan, a hook or `record-commit` already recorded is not recorded again. Hooks and
  `setup-hooks` keep working as an optional fast path.
- Add facts: `fact set KEY VALUE --source NAME [--observed]`, `fact unset`
  and `facts [KEY] [--drift]` record what each source says about a key and
  list the keys whose sources disagree. `orient` reports those keys in a
  drift section (`drift` in its JSON) and lists a tracked repository it could
  not read among its problems. Planar edits no document and no fact to
  resolve drift.
- Add migrations 0004 (`repositories`, `repository_heads`) and 0005
  (`facts`). `export` is unchanged: the new tables are machine-local and
  stay out of the workspace's version 1 format.

## v0.1.0-native.8 (2026-12-14)

- `attribute` and `attach` find a recorded commit by its hash, from its clone
  or any worktree of it, and after the worktree it was made in is removed;
  a hash or a prefix of at least seven digits works outside the repository,
  and `--repo` tells apart two recorded commits with one hash. A work item
  names the commit's clone, not the worktree. Migration 0003 adds the
  `clones` table, filled by capture and `record-commit` (#59).

## v0.1.0-native.7 (2026-12-10)

- Remove the deprecated spec and conductor plugins, with their evaluation
  workspace, evaluation docs and formal models. Their last versions are at
  the tags `planar-plugin-v0.1.0` and `conductor-v0.1.1`.
- Rename the ledger plugin `planar` and move it to `plugins/planar/`
  (0.3.0): its skills are `/planar:*`, and it installs as `planar@planar`.
- The standalone CLI finds its ledger from `--ledger PATH` or the
  `PLANAR_LEDGER` variable, a directory or a database file; `--directory`
  and `--database` still win (#52).
- The ledger plugin (0.2.0) leaves the ledger to the CLI: its commands name
  none, and `PLANAR_LEDGER` reaches the CLI directly (#52).
- Correct the help for `history --search`: it ignores case only (#51).
- Add the ledger plugin: skills for Claude Code and Codex over the CLI, with
  model-free tests in `make plugin-test` (#45, #46, #47, #48).
- Deprecate the spec and conductor plugins (#32).
- Add module comments to the native Zig files (#31).
- Run the ledger workflow by hand only (#30).
- Name the managed worktree's branch from `worktree_branch` (#29).
- Document installation of the published standalone ledger (#28).

## v0.1.0-native.6 (2026-12-08)

The first tagged release: the standalone ledger CLI for macOS and Linux on
ARM64.

- Standalone CLI: build a standalone Zig CLI for local work ledger
  operations (#24); upgrade original workspace databases (#25); import
  snapshots and restore home backups (#26); transfer and accept authority
  (#27).
- Ledger: read workspace exports for orientation and historical lookup (#10);
  persist commit receipts before Git exits (#11); migrate workspace history
  and track local work through one CLI (#12); fence concurrent work claims
  and traverse dependencies (#13); transfer authority explicitly between
  independent ledger homes (#14); adopt existing workspace databases
  transactionally (#15); accept commit receipts from existing hook managers
  (#16); preserve same-second commit observation order (#17); track parts of
  work independently across ledger homes (#19); validate imported history
  and preserve literal search semantics (#20); recognize existing ledger
  databases before schema changes (#21).
- Spec plugin: compare spec check evidence through pipes, without temporary
  files or `rm` (#1); confirm a hand-off only by a statement that the
  previous driver stopped (#2). The plugin's skills, agents, profiles,
  references and the conductor plugin were added before these pull requests.
- Documentation: name Centurion, the spec bundle contract and the conductor
  (#3); rename planar-impulsor to impulsor (#4); link the repositories at
  their address in locusipse (#5); link the Python and plugin standards
  (#6); name the owning product and its inbox (#7); add the spec's anchor and
  the decision records (#8); document the Planar and Forma split (#9);
  document the shipped ledger and its verification commands (#18); preserve
  the architecture anchor cited by accepted ADRs (#22); point spec authors to
  standalone Forma (#23).
