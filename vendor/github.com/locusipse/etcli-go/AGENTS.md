# etcli-go

The Go command-line library: a tree of commands, flags, positionals and flag
groups written as Go values, parsed by reflection into a program's own
structs, with generated help and error lines. It is the sibling of etcli-zig
and etcli-cpp and agrees with etcli-zig's output byte for byte. Standard
library only, no cgo. The repository is public, under the MIT licence.

Follow [project-standards](https://github.com/locusipse/project-standards)
for Go. This guide adds only what is specific to this repository.

## Context routing table

| If the work is about… | Read first |
|---|---|
| What the library is, its status and a first program | [README.md](README.md) |
| The tree types: `Cmd`, `Flag`, `Positional`, `FlagGroup`, `Kind` | [tree.go](tree.go) |
| Checking a tree: every defect, in walk order | [check.go](check.go) |
| Parsing a command line, groups, suggestions | [parse.go](parse.go), [suggest.go](suggest.go) |
| Typed handlers and filling a struct by reflection | [args.go](args.go) |
| Values: etcli-zig's duration syntax, numbers | [value.go](value.go) |
| Help text and its layout | [help.go](help.go) |
| Shell completion scripts, the `completion` built-in, and their pinned output | [completion.go](completion.go), [completion_test.go](completion_test.go), [completion_behaviour_test.go](completion_behaviour_test.go), [completion_zsh_test.go](completion_zsh_test.go), [completion_builtin_test.go](completion_builtin_test.go), [testdata/completion/](testdata/completion/), [docs/guides/completions.md](docs/guides/completions.md) |
| Parse errors and the `error:` line | [errors.go](errors.go) |
| The environment fallback (`WithEnv`) | [env.go](env.go) |
| `Run`, `Dispatch`, `Main`, exit codes, colour | [run.go](run.go) |
| The tests that compare with etcli-zig, and where its output came from | [agreement_test.go](agreement_test.go), [testdata/etcli-zig/SOURCE](testdata/etcli-zig/SOURCE) |
| A first program: install, two commands, help, an error, the test of the tree | [docs/quickstart.md](docs/quickstart.md) |
| How to do one task: commands, flags, handlers, errors, help, organizing, testing | [docs/guides/README.md](docs/guides/README.md) |
| The code the quickstart, guides and README copy their snippets from, and the test that keeps them in step | [examples/](examples/), [examples/snippets_test.go](examples/snippets_test.go) |
| Building, testing, pull requests | [CONTRIBUTING.md](CONTRIBUTING.md) |
| What changed | [CHANGELOG.md](CHANGELOG.md) |
| The package documentation, the first page of `go doc` | [doc.go](doc.go) |
| The pull request template | [.github/pull_request_template.md](.github/pull_request_template.md) |
| The licence (MIT) | [LICENSE](LICENSE) |
| Branches, commits and pull requests | [Git rules](https://github.com/locusipse/project-standards/blob/main/general/git.md) |

Register every new top-level directory or document in this table.

A Go block in the README or `docs/` is copied from a file in `examples/` and
names it in the line before it (`<!-- from examples/<file>.go -->`); a
transcript names the example whose output it shows (`<!-- output of
examples/<file>.go -->`). Change the example first, then the document;
`go test ./...` fails when the two differ.

## Rules

- **Nothing private goes here.** The repository is public: no
  links to or content from private locusipse repositories, product plans or
  internal names. The only other repositories this one names are etcli-zig,
  etcli-cpp and kdl-go.
- **Standard library only.** No `require` in `go.mod`, no cgo. A feature that
  needs a dependency is out of scope.
- **Agreement with etcli-zig.** The help text, the error lines and the order
  of the parse checks are etcli-zig's. The files under
  `testdata/etcli-zig/` are copies of its snapshots and of the output of a
  program built on it; they change only when etcli-zig's behaviour changes,
  with a new commit named in `SOURCE`. Where Go differs on purpose, the
  difference is documented in the code and in the CHANGELOG.
- **The tree is plain data.** Nothing in a tree is generated or global. `Parse`,
  `Dispatch` and `WriteHelp` read it and never change it, so one tree serves
  concurrent callers; `go test -race` covers this.
- **Check replaces the compiler.** A rule etcli-zig enforces at compile time
  is a defect `Check` reports. A new rule comes with a test in
  `check_test.go`.
- **Compatibility is named.** A change to the exported API, to a help line or
  to an error line says so in the CHANGELOG.
- **No automatic CI.** No workflow with a push, pull request or tag trigger
  may be added. Run the verify commands in
  [CONTRIBUTING.md](CONTRIBUTING.md#build-and-test) locally.

## Workflow

Follow [git.md](https://github.com/locusipse/project-standards/blob/main/general/git.md):
branch by intent, never commit to `main`, open draft pull requests, and
the owner merges. Sign off every commit (`git commit -s`).

Every change starts with a proposal, whose number is the change ID
`P-<number>`. Every branch and pull request of the change carries it: the
branch description starts `p-<number>-` and the PR title starts
`P-<number> `. Commit subjects end with ` (P-<number>)`.

Before reporting work done, run the commands in
[CONTRIBUTING.md](CONTRIBUTING.md#build-and-test); they are kept there only.
