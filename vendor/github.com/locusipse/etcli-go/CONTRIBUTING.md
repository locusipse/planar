# Contributing to etcli-go

etcli-go is a small Go library with no dependency outside the standard
library, so the loop is simple. The organization's code of conduct and
security policy apply; GitHub links them from this repository once it is
public.

## Prerequisites

- Go 1.22 or newer (`go.mod` says which).
- Zig 0.17.1, only to regenerate the agreement files under
  `testdata/etcli-zig/` (see its `SOURCE`). The tests do not need it.

## Build and test

```sh
go vet ./...
gofmt -l .        # must print nothing
go test ./...
go test -race ./...
```

Run these before pushing. They are the gate: CI does not run by itself.

The tests are in three groups:

- **Beside the code.** Checks of a tree (`check_test.go`), parsing
  (`parse_test.go`), typed handlers (`args_test.go`), the runner
  (`run_test.go`), errors, help and values.
- **Agreement with etcli-zig** (`agreement_test.go`). The same trees built in
  Go are compared with etcli-zig's help, its error lines and its environment
  fallback, byte for byte, plain and coloured. The expected text is in
  `testdata/etcli-zig/`; `SOURCE` names the etcli-zig commit and how the
  files were made. To follow a newer etcli-zig, regenerate the files from
  that commit, update `SOURCE` and say so in the pull request.
- **Examples** (`examples/`). Runnable examples, one for the quickstart and one
  for each guide, with their output checked by `go test`. `snippets_test.go`
  fails when a Go block or a transcript in `README.md` or `docs/` differs from
  the example it names. Change the example, then the document.

## Pull requests

- One logical change per pull request, on a branch named by intent
  (`feat/`, `fix/`, `ref/`, `docs/`, `test/`, `build/`).
- Add an entry under `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md) for any
  change a user can see.
- Give the result of the commands above in the pull request.
- Say when a change breaks compatibility: the exported API, a help line, an
  error line or an exit code.
- Sign off every commit (`git commit -s`).

## Reporting bugs

Open an issue with your Go version and the smallest tree and command line
that show the problem. Report security issues privately, as the security
policy says, not in an issue.
