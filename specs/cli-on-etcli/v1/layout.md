# Layout: Planar's CLI on etcli

**Shape:** Forma Baseline 0.1.0. **Version:** v1, draft. Every path is
relative to the planar repository. "New", "changed" and "deleted" are
relative to `48fafb8`. Each row cites the design in
[tech-spec.md](tech-spec.md) or the requirement in [prd.md](prd.md) it
serves.

## Paths, responsibilities and design citations

| Layout ID | Path | Responsibility | Design or requirement ID |
|---|---|---|---|
| LAY-1 | `.gitmodules` (new) | Declares the `extern/etcli-zig` submodule, URL `../etcli-zig.git`. | TS-1 |
| LAY-2 | `extern/etcli-zig` (new, submodule) | etcli-zig at `4685df9` (D-4), later `v0.3.0`. Never edited here. | TS-1, TS-10 |
| LAY-3 | `build.zig` (new) | The executable, SQLite, the migration catalog and the etcli module; the install path; the `test` step; the missing-submodule message. | TS-1, TS-8 |
| LAY-4 | `build.zig.zon` (new) | Package name, `minimum_zig_version`, the `etcli` path dependency, `paths`. | TS-1 |
| LAY-5 | `Makefile` (changed) | Generated inputs as today; `native` runs `zig build`; `native-test` adds `zig build test`. | TS-1, TS-8 |
| LAY-6 | `.github/workflows/ledger.yml` (changed) | Checks out submodules. Still `workflow_dispatch` only. | TS-1 |
| LAY-7 | `native/main.zig` (changed) | Configuration, the root `cli.Cmd` and its `comptime` check, the `leaf` helper, `runCommand`, `run` (version, parse, help, errors, exit codes) and `pub fn main`. No `usage`, `Options`, `openLedger` or `canonical`, and no `cli.run`, `cli.handler` or file-scope variable. | TS-2, TS-3, TS-4, PRD-R3 |
| LAY-8 | `native/context.zig` (new) | `Context`: `capture.Context`, the stdout writer, the current directory. | TS-4 |
| LAY-9 | `native/session.zig` (new) | `paths`, `open` (formerly `openLedger`), `drain`, `canonical`. No etcli. | TS-5 |
| LAY-10 | `native/output.zig` (new) | `workResult`, `path` and `rows` rendering. No etcli. | TS-5 |
| LAY-11 | `native/handlers.zig` (new) | `handlers.<domain>.<verb>` namespaces. | TS-7 |
| LAY-12 | `native/handlers/ledger/{orient,list,history,export,import,restore,migrate}.zig` (new) | The 8 ledger verbs. | TS-2, TS-5, TS-7 |
| LAY-13 | `native/handlers/hooks/{setup_hooks,capture_head}.zig` (new) | The 2 hook verbs. | TS-2, TS-5, TS-7 |
| LAY-14 | `native/handlers/work/{new,update,link,event,home,part_of,blocked_by,dependencies}.zig` (new) | The 8 work-item verbs. | TS-2, TS-6, TS-7 |
| LAY-15 | `native/handlers/claims/lease.zig` (new) | `claim`, `renew`, `release`, `complete`. | TS-2, TS-6, TS-7 |
| LAY-16 | `native/handlers/commits/{record_commit,attach,attribute}.zig` (new) | The 3 commit verbs. | TS-2, TS-6, TS-7 |
| LAY-17 | `native/handlers/authority/{transfer,accept}.zig` (new) | The 2 authority verbs. | TS-2, TS-5, TS-6, TS-7 |
| LAY-18 | `native/handlers_test.zig` (new) | The run tests on a temporary ledger. | TS-8 |
| LAY-19 | `native/work.zig` (changed) | `work.parse`, `has` and `number` deleted. `Command`, `Args`, `Tx` and `execute` unchanged. | TS-6 |
| LAY-20 | `native/test_cli.py` (changed) | The contract checks TEST-2 to TEST-6 added; every existing test kept. | TS-8 |
| LAY-21 | [`docs/spec.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/spec.md), [`docs/architecture.md`](https://github.com/locusipse/planar/blob/faaa903878c92af0f0307b1b5d6f17591a9bc9c6/docs/architecture.md), `AGENTS.md`, `README.md` (changed) | The build and the layout described. | TS-9 |
| LAY-22 | `specs/cli-on-etcli/v1/` (new) | This spec. | PRD-R8 |

Paths not touched: `native/vendor/` (SQLite stays vendored, D-1), `ledger/`,
`migrations/`, the SQL files, `capture.zig`, `queries.zig`, `view.zig`,
`snapshot.zig`, `transfer.zig`, `migrations.zig`, `sqlite.zig`, `plugins/`
and `evals/`.

Shared paths that order the tasks: `native/main.zig` (T-003, T-004),
`native/test_cli.py` (T-002, T-004), `build.zig` (T-001, T-005),
`extern/etcli-zig` (T-001, T-007), and the docs of LAY-21 (T-006).
