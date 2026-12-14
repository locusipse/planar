# Planar

![Two surveyors map the course of a Roman road through the hills.](images/banner.webp)

Planar is the ledger of in-flight work. It records who holds each piece of
work and the context another person or agent needs to pick it up. It ships a
standalone command-line program, a Python command-line program over the same
SQLite database, a Git hook that captures commits, and the planar plugin:
skills for Claude Code and Codex over the command line.

## Status

Status (2026-12-14): the standalone CLI is published as release
[0.1.0-native.8](https://github.com/locusipse/planar/releases/tag/v0.1.0-native.8)
for macOS on Apple silicon and Linux on ARM64; other hosts build it from
source. The Python CLI in `ledger/` and the standalone CLI read and write the
same ledger, import and restore workspace exports, and hand authority over
between ledger homes.

The planar plugin (`plugins/planar/`) gives agents skills over the CLI. Its
skills are checked by model-free tests (`make plugin-test`), and live runs on
Claude Code and Codex passed when it was built.

The deprecated spec and conductor plugins were removed from the default
branch (ADR 0013). Their last versions are at the tags
`planar-plugin-v0.1.0` and `conductor-v0.1.1`.

## Getting started

Download the executable for your host and `SHA256SUMS` from the
[0.1.0-native.8 release](https://github.com/locusipse/planar/releases/tag/v0.1.0-native.8).
Run the matching command in your download directory and compare its output
with the entry for that filename in `SHA256SUMS`.

| Host | Verify the download |
|---|---|
| macOS on Apple silicon | `shasum -a 256 planar-aarch64-macos` |
| Linux on ARM64 | `sha256sum planar-aarch64-linux-musl` |

Once the checksum matches, install the executable at a persistent path.
For example, on macOS:

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 planar-aarch64-macos "$HOME/.local/bin/planar"
"$HOME/.local/bin/planar" --version
"$HOME/.local/bin/planar" --directory ./work-ledger orient --offline
```

Every command names its ledger with `--directory DIR`, `--database FILE` or
`--ledger PATH` (a directory or a database file). `PLANAR_LEDGER` supplies
`--ledger` when none of the three is given, so with
`export PLANAR_LEDGER=./work-ledger` the last line above is
`planar orient --offline`. The standalone binary reads it; the Python CLI
does not.

On Linux, use `planar-aarch64-linux-musl` as the source for `install`.
The binary includes SQLite. Git capture requires Git. For a source build,
run `git submodule update --init` once, then `make native`.

The Python CLI is also available from this checkout with Python 3.12 or newer:

```sh
ledger/planar --directory ./work-ledger import workspace-export.json
ledger/planar --directory ./work-ledger history --search handoff
```

Choose a private directory outside a tracked working tree. A new ledger can
also start empty. Run `ledger/planar --help` for
writes, commit attribution, exports and the read-only snapshot reader.

## Repository layout

| Path | Holds |
|---|---|
| `ledger/` | The Python CLI, store, Git hook, migration reader and tests |
| `native/` | The standalone Zig CLI |
| `migrations/` | The ledger's SQL migrations ([catalog](migrations/README.md)) |
| `plugins/planar/` | The [planar plugin](plugins/planar/README.md): orient, claim commits, track work items, hand work to another home, search history, all through the CLI |
| `evals/ledger/` | The planar plugin's model-free tests |

The repository marketplace, `.claude-plugin/marketplace.json`, points to
`plugins/planar/`.

## Documentation

| Document | What it covers |
|---|---|
| [Development commands](docs/guides/development.md) | Ledger and plugin tests, and installing the plugin |
| [History](docs/history.md) | The original Planar and its archive |
| [Changelog](CHANGELOG.md) | What changed in each release |
| [Contributing](CONTRIBUTING.md) | How to contribute |

## License

MIT; see [LICENSE](LICENSE).
