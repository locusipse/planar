# Testing spec: Planar's CLI on etcli

**Shape:** Forma Baseline 0.1.0. **Version:** v1, draft. Checks for the
requirements in [prd.md](prd.md); the design is in
[tech-spec.md](tech-spec.md).

## Common checks

Every task that touches code runs these before it is done:

- **TEST-C1:** `make native-test`. It builds, runs `zig fmt --check native`,
  `zlint --deny-warnings native` and SQLFluff, then `native/test_cli.py`.
  After T-001 it also runs `zig build test`.
- **TEST-C2:** `make ledger-test` and `make sqlx-test`. The Python ledger
  and the migrations must not move.
- **TEST-C3:** the `zig:module-comment` *Detect:* search of project-standards
  `zig/docs/comments.md`, over `native/`, lists no file.

## Checks, failure cases and coverage

| Requirement ID | Check ID | Fixture and action | Expected result |
|---|---|---|---|
| PRD-R1 | TEST-1 | Run the `zig:cli-etcli` *Detect:* search of [STD] over `native/*.zig`, `native/handlers/**/*.zig` and `native/context.zig`. Also `grep -nE 'const usage\|const Options\|pub fn parse' native/main.zig native/work.zig`. | The search prints only the lone `--version` check in `main.zig`, which [STD] and TS-3 allow, and the grep prints nothing. Amended in T-004: the first draft said the search prints nothing, but the search matches that one check too. |
| PRD-R2 | TEST-2 | In `test_cli.py`, on a temporary ledger, the exit-code contract. Assert each code exactly, not just non-zero: <br>• `list --bogus` → 2<br>• `history --item 1 --unattached` → 2<br>• `migrate sideways` → 2<br>• `restore F` without `--previous-home-offline` → 2<br>• no `--directory` or `--database` → 2<br>• `--directory D --database F list` → 2<br>• `part-of 1` with neither `--parent` nor `--clear` → 2<br>• `claim 1` without `--holder` → 2<br>• `claim 99 --holder a` → 1 with stderr exactly `error: planar: UnknownWorkItem\n`<br>• `claim 1 --holder a --seconds 0` → 1 with `error: planar: InvalidLeaseDuration` | Each exit code is as listed. Each exit-2 case writes one stderr line starting `error: `. Catches a build that maps usage errors to 1, or that loses a per-verb requirement. |
| PRD-R5 | TEST-3 | `--version`; `--help`; `claim --help`. | `--version` prints exactly `planar 0.1.0-native.6\n` and exits 0, so neither a doubled `planar planar …` nor a missing newline passes. `--help` exits 0 and names `orient`, `claim` and `transfer`. `claim --help` exits 0 and names `--holder` and `--seconds`. |
| PRD-R2 | TEST-4 | One item, then `new T --next n --directory D --json`, then `--directory D --json new T2 --next n`. | Both exit 0 and print a JSON number, the new item's ID, and the IDs differ. A tree that takes root flags only before the verb fails the first. |
| PRD-R2 | TEST-5 | Bare `planar`; bare `planar migrate`; `--directory D` alone; `--directory D migrate`. | The bare ones exit 0 and print help: the root's, then `migrate`'s with `up` and `down`. With `--directory D`, both still exit 2, as today, with etcli's one-line error `missing subcommand [in: planar]` and `[in: migrate]`: a tail of only flags names no command, so etcli reports it. Amended in T-004, when etcli said `unknown subcommand (got --directory)`, and again for etcli v0.3.1; the first draft expected help for these too. |
| PRD-R2 | TEST-6 | `new "" --next x`; `event ""`. O-1, accepted. | Both exit 2, and the ledger has no new item and no new event. |
| PRD-R2 | TEST-7 | The whole of `native/test_cli.py` as it is at `48fafb8`, against the new binary and the Python reference. | Every existing test passes unchanged. That covers the same stdout, the same ledger and the same refusals for every command line it runs, including transfer, accept, restore and migrations. |
| PRD-R3, PRD-R4 | TEST-8 | Run the `zig:cli-handlers` *Detect:* search of [STD]. Then `grep -nE '^(pub )?var ' native/main.zig`. Then count the leaves with `planar <group> --help` for each group and from `cli.validate`'s tree, or by reading `main.zig`. Then review `main.zig` against PRD-R3. | The search prints `native/main.zig: on etcli, 0 .run in main.zig`. The grep prints nothing: no file-scope context. There are 27 leaves, each from a handler file. Review finds only the three parts of PRD-R3. |
| PRD-R4, PRD-R7 | TEST-9 | `zig build test` (in TEST-C1). Then, for each file under `native/handlers/`, `grep -c '^test "'`. | Every handler file has at least one test, and every test passes. The run tests include one per domain of TS-7, plus `claim` then `renew` with the returned generation, whose ledger then shows generation 1 and a later expiry. |
| PRD-R6 | TEST-10 | A fresh clone into a temporary directory, then `git submodule update --init`, `make native`, `make native TARGET=aarch64-linux-musl`, and `zig-out/native/planar --version`. Then a second fresh clone without the submodule step, and `make native`. | The first clone writes both binaries at the PRD-R6 paths and the version runs. In the second, `make native` fails with output containing `extern/etcli-zig is missing`. |
| PRD-R8 | TEST-11 | Review: follow `AGENTS.md` and [`docs/spec.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/spec.md) §Standalone executable from a fresh clone; check the routing table and the architecture's layout. | The documented commands build and test. The routing rows for `native/handlers/`, `extern/` and `specs/` resolve. The layout matches LAY-7 to LAY-18. |
| PRD-R9 | TEST-12 | After T-007's pin move: `git -C extern/etcli-zig describe --tags --exact-match`, then TEST-C1. | It prints `v0.3.0`, and TEST-C1 passes. |

## Coverage

| Requirement | Checks |
|---|---|
| PRD-R1 | TEST-1 |
| PRD-R2 | TEST-2, TEST-4, TEST-5, TEST-6, TEST-7 |
| PRD-R3 | TEST-8 |
| PRD-R4 | TEST-8, TEST-9 |
| PRD-R5 | TEST-3 |
| PRD-R6 | TEST-10 |
| PRD-R7 | TEST-9 |
| PRD-R8 | TEST-11 |
| PRD-R9 | TEST-12 |
