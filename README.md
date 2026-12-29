# Planar

![Two surveyors map the course of a Roman road through the hills.](images/banner.webp)

Planar is the ledger of in-flight work. It records who holds each piece of
work and the context another person or agent needs to pick it up. It ships a
command-line program written in Go over a SQLite database, a Git hook that
captures commits, and the planar plugin: skills for Claude Code and Codex over
the command line. It reads commits
from the Git repositories you track, so a commit needs no hook, and records
facts from their sources and reports where they disagree.

## Status

Status (2026-12-28): Planar is one program, written in Go. The published
release is [0.2.0](https://github.com/locusipse/planar/releases/tag/v0.2.0),
for macOS and Linux on ARM64 and x86-64. The releases up to 0.1.0-native.11
were an earlier executable over the same ledger;
[older releases](docs/guides/registry.md#older-releases) says what a ledger
that 0.2.0 has opened needs before they can read it.

The ledger imports and restores workspace exports, hands authority over between
ledger homes, scans the repositories you track and keeps facts with drift
([Tracking repositories and facts](#tracking-repositories-and-facts)).

The planar plugin (`plugins/planar/`) gives agents skills over the CLI. Its
skills are checked by model-free tests (`make plugin-test`), and live runs on
Claude Code and Codex passed when it was built.

The deprecated spec and conductor plugins were removed from the default
branch. Their last versions are at the tags `planar-plugin-v0.1.0` and
`conductor-v0.1.1`.

## Getting started

Download the file for your host and `SHA256SUMS` from a
[release](https://github.com/locusipse/planar/releases).

| Host | File | Verify the download |
|---|---|---|
| macOS on Apple silicon | `planar-aarch64-macos` | `shasum -a 256 planar-aarch64-macos` |
| Linux on ARM64 | `planar-aarch64-linux-musl` | `sha256sum planar-aarch64-linux-musl` |
| macOS on x86-64 | `planar-x86_64-macos` | `shasum -a 256 planar-x86_64-macos` |
| Linux on x86-64 | `planar-x86_64-linux-musl` | `sha256sum planar-x86_64-linux-musl` |

Compare the output with the entry for that file in `SHA256SUMS`. Once the
checksum matches, install the file at a persistent path. For example, on macOS
on Apple silicon:

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 planar-aarch64-macos "$HOME/.local/bin/planar"
"$HOME/.local/bin/planar" --version
"$HOME/.local/bin/planar" --directory ./work-ledger orient --offline
```

To upgrade, replace the file at the same path. The ledger needs no change, and
hooks installed by `setup-hooks` keep working, except one installed by the
earlier Python CLI, which records nothing any more. In that repository run

```sh
git config --unset core.hooksPath
planar --directory "$(git config planar.ledgerDirectory)" setup-hooks --repo .
```

A command names its ledger with `--directory DIR`, `--database FILE` or
`--ledger PATH` (a directory or a database file). `PLANAR_LEDGER` supplies
`--ledger` when none of the three is given, so with
`export PLANAR_LEDGER=./work-ledger` the last line above is
`planar orient --offline`. From 0.2.0, a command with no ledger named uses the
one in Planar's home, `PLANAR_HOME` or `~/.planar`
([the guide](docs/guides/registry.md#the-home)).

The program includes SQLite. Scanning and capture require Git.

To build from source, install Go and run `make build`; the program is
`go-out/planar`. `go.mod` names the toolchain and the dependencies are in
`vendor/`, so no C compiler is needed.

Choose a private directory outside a tracked working tree. A new ledger can
start empty, or load a workspace export:

```sh
planar --directory ./work-ledger import workspace-export.json
planar --directory ./work-ledger history --search handoff
```

Run `planar --help` for writes, commit attribution and exports.

## Tracking repositories and facts

The ledger finds commits by reading Git; it needs no hook. Tell it which
repositories to read, then scan:

```sh
planar repo add ../planar          # any checkout; the ledger keeps its clone
planar sync                        # scan every tracked repository now
planar sync --repo ../planar       # scan one
planar repo list
planar repo remove ../planar
```

A scan reads only local Git, so it works offline. `orient` runs it first
(also with `--offline`, which leaves out only the GitHub questions; `orient
--no-scan` skips the scan for a caller that has just run `sync`). A repository
whose branch heads did not move since the previous scan costs one Git process,
the read of its branch heads. `repo add`
takes the baseline itself: it notes the branch heads and records no commit,
so a commit made after `repo add` is seen by the next scan. Each scan records, for every local branch whose head
moved, the commits reachable from the head and from no head the previous scan
saw, oldest first, with the branch, subject and commit time, and the worktree
that has the branch checked out (otherwise the clone). Merge commits GitHub
made (committer `noreply@github.com` and more than one parent) are skipped;
a commit with that committer and one parent, made in GitHub's web editor, is
recorded, and a commit already
recorded by a scan, a hook or `record-commit` is never recorded twice: a
commit is recorded once per clone, whatever worktree path a record carries. A
branch made and deleted between two scans is not seen.

The ledger also holds facts: what each source says about a key. Planar reads
no document and asks no forge; the tools that know a fact record it.

```sh
planar fact set repo/example/visibility public --source github --observed
planar fact set repo/example/visibility private --source settings.toml
planar facts --drift                # keys whose sources disagree
planar fact unset repo/example/visibility --source settings.toml
```

`--observed` marks a source that observes the thing itself; without it the
source declares the value. A source's value is replaced by the next `fact
set`, and keeps its set time while the value stays the same. `facts [KEY]`
lists every fact with each source, value and set time; `orient` ends its
report with the drifting keys. Planar never edits a document or a fact to
resolve drift.

The tracked repositories, the heads of their last scan and the facts are not
part of `export`, which stays the workspace's version 1 format.

## The registry of projects

From 0.2.0, Planar's home also holds a registry of the machine's projects:
where their folders and repositories are, which directory belongs to which
project, what projects require of each other, and workspaces that group them.
Another program or a person tells it; it opens no project's files.

```sh
planar project tell game --folder ~/projects/game --repo app="$HOME/src/game"
planar which                       # from anywhere inside ~/src/game
planar project show game           # with the work in flight on it
planar map                         # all of it on one terminal screen
planar explorer                    # all of it on a local web page
```

The [web page](docs/guides/registry.md#the-web-page) is a separate program,
[planar-explorer](https://github.com/locusipse/planar-explorer); everything else works without it.

[The home and the registry of projects](docs/guides/registry.md) has the
commands, the [map](docs/guides/registry.md#the-map) and the JSON contract.

## Repository layout

| Path | Holds |
|---|---|
| `cmd/planar/` | The command line |
| `internal/` | The ledger, the storage boundary and the output formats |
| `migrations/` | The ledger's SQL migrations ([catalog](migrations/README.md)) |
| `tests/` | Black-box tests of the command line, and the SQLx check |
| `vendor/` | The Go dependencies, each with its licence |
| `plugins/planar/` | The [planar plugin](plugins/planar/README.md): orient, claim commits, track work items, hand work to another home, search history, all through the CLI |
| `evals/ledger/` | The planar plugin's model-free tests |

The repository marketplace, `.claude-plugin/marketplace.json`, points to
`plugins/planar/`.

## Documentation

| Document | What it covers |
|---|---|
| [The home and the registry](docs/guides/registry.md) | `PLANAR_HOME`, the registry's commands and what programs can rely on |
| [Settings](docs/guides/settings.md) | `planar config`: what can be set on a machine |
| [Development commands](docs/guides/development.md) | Building, tests, release files and installing the plugin |
| [History](docs/history.md) | The original Planar and its archive |
| [Changelog](CHANGELOG.md) | What changed in each release |
| [Contributing](CONTRIBUTING.md) | How to contribute |

## License

MIT; see [LICENSE](LICENSE).
