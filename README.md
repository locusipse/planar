# Planar

Planar is the ledger of in-flight work. It records who holds each piece of
work and the context another person or agent needs to pick it up. It ships a
standalone command-line program, a Python command-line program over the same
SQLite database, a Git hook that captures commits, and the ledger plugin:
skills for Claude Code and Codex over the command line. The repository also
holds two deprecated plugins, the spec plugin and the conductor.

## Status

Status (2026-12-09): the standalone CLI is published as release
[0.1.0-native.6](https://github.com/locusipse/planar/releases/tag/v0.1.0-native.6)
for macOS on Apple silicon and Linux on ARM64; other hosts build it from
source. The Python CLI in `ledger/` and the standalone CLI read and write the
same ledger, import and restore workspace exports, and hand authority over
between ledger homes. The spec and conductor plugins are deprecated
(ADR 0013): they serve only projects already under way and get no new
features.

The ledger plugin (`plugins/ledger/`) is new and not yet verified on a host:
its skills are checked by model-free tests (`make plugin-test`), and its live
runs on Claude Code and Codex are pending. It is named `ledger` until the
deprecated plugin leaves this repository, then takes the name `planar`.

## Getting started

Download the executable for your host and `SHA256SUMS` from the
[0.1.0-native.6 release](https://github.com/locusipse/planar/releases/tag/v0.1.0-native.6).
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
| `plugins/ledger/` | The [ledger plugin](plugins/ledger/README.md): orient, claim commits, track work items, hand work to another home, search history, all through the CLI |
| `plugins/planar/` | The deprecated spec plugin; its namespace remains `planar` |
| `plugins/conductor/` | The deprecated [conductor](plugins/conductor/README.md), which starts and follows Planar runs in host sessions through impulsor; Planar does not depend on it |
| `evals/` | The evaluation workspace ([README](evals/README.md)); `evals/ledger/` holds the ledger plugin's model-free tests |

The repository marketplace points to the plugins under `plugins/`; each has
its own manifest name.

## Documentation

| Document | What it covers |
|---|---|
| [Development commands](docs/guides/development.md) | Ledger tests and the evaluation targets |
| [Installing the deprecated plugins](docs/guides/plugin-installation.md) | Marketplace and local-checkout installation for projects already under way |
| [Evaluations](docs/evals/README.md) | The harness, cases and measurements |
| [Formal models](docs/formal/README.md) | TLA+ models of routing, spec gates and the task lifecycle |
| [History](docs/history.md) | The original Planar and its archive |
| [Changelog](CHANGELOG.md) | What changed in each release |
| [Contributing](CONTRIBUTING.md) | How to contribute |

## License

MIT; see [LICENSE](LICENSE).
