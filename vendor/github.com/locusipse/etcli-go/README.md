# etcli-go

A Go library for command-line programs. A program declares its commands,
flags, positional arguments and flag groups as a tree of Go values; etcli-go
parses a command line against the tree, fills a struct of the program's own,
and writes the help and the error lines.

It is the Go sibling of [etcli-zig](https://github.com/locusipse/etcli-zig)
and [etcli-cpp](https://github.com/locusipse/etcli-cpp). It has the same shape
as both: a tree of commands, flags, positionals and flag groups, with the
same command lines, help and error lines. The help and error output is tested
byte for byte against etcli-zig's own output; it is not compared with
etcli-cpp.

It writes shell completions for bash, zsh and fish (its own scripts, not
etcli-zig's). It does not generate man pages or a command schema yet, and it
has no dependency beyond the Go standard library.

## Status

Status (2026-12-18): the core is in place and agrees with etcli-zig. It
covers the tree types and `Check`, `Parse`, typed handlers, `Dispatch`,
`WriteHelp`, `WriteCompletion`, `WithEnv`, `Run` and `Main`, parse errors with
suggestions, and etcli-zig's duration syntax.

Not yet: man pages, the command schema, and a release. There is
no tagged version, so the API can still change.

Go cannot check a tree when it compiles, as Zig and C++ do. `Check` reports
every defect of a tree at once; call it in one test of your program. `Run`
panics with the same report if an unchecked tree is broken.

## Getting started

The requirements and how to install the library are in
[docs/quickstart.md](docs/quickstart.md#install).

A tree with one command, one flag, one positional and a handler:

<!-- from examples/readme/readme_test.go -->
```go
type greetArgs struct {
	Times int64  // --times, with its default
	Shout *bool  // --shout, absent unless given
	Name  string // <name>
}

var root = etcli.Cmd{
	Name: "tool",
	Cmds: []etcli.Cmd{{
		Name: "greet",
		Desc: "Print a greeting",
		Flags: []etcli.Flag{
			{Long: "--times", Short: 'n', Kind: etcli.Int, Default: int64(1), Desc: "How many times"},
			{Long: "--shout", Kind: etcli.Bool, Desc: "Use capitals"},
		},
		Positionals: []etcli.Positional{{Name: "name", Desc: "Who to greet"}},
		Run: etcli.Handle(func(ctx context.Context, a *greetArgs) error {
			for i := int64(0); i < a.Times; i++ {
				fmt.Println("hello,", a.Name)
			}
			return nil
		}),
	}},
}

func TestTree(t *testing.T) {
	if err := etcli.Check(root); err != nil {
		t.Fatal(err)
	}
}

func main() {
	etcli.Main(root, etcli.Options{Version: "tool 0.1.0"})
}
```

The handler's struct gets one field per flag and positional. A field's name
is the exported form of the flag or positional (`--dry-run` is `DryRun`);
a tag, `etcli:"--other"`, binds another name. A pointer field is absent when
the flag is absent, a plain field holds its default or is required, a
`[]string` takes a list or the rest of the line, and an `int` counts. The
table of field types is in the documentation of `Handle`
(`go doc github.com/locusipse/etcli-go Handle`).

<!-- output of examples/readme/readme_test.go -->
```text
$ tool greet -n 2 ana
hello, ana
hello, ana
$ tool greet
error: required positional missing: <name>
exit 2
$ tool gret ana
error: unknown subcommand (got gret) [in: tool]; did you mean greet?
exit 2
```

The error lines go to standard error with exit code 2, a handler's error with
exit code 1, and help goes to standard output. `--version` and `--about` are
built in when `Options` gives their text. A program that wants its own
output calls `Parse` or `Dispatch` instead of `Run`.

## Documentation

| Document | What it covers |
|---|---|
| [Quickstart](docs/quickstart.md) | Install, a program with two commands, its help and an error, and the test that checks its tree |
| [Guides](docs/guides/README.md) | One task each: commands and groups, flags and arguments, handlers and typed arguments, errors and exit codes, help, organizing a CLI, testing a CLI |
| [Examples](examples/) | The programs the quickstart and guides copy their code from; `go test ./...` runs them and checks their output |
| [API reference](https://pkg.go.dev/github.com/locusipse/etcli-go) | Every exported name (`go doc github.com/locusipse/etcli-go`) |
| [AGENTS.md](AGENTS.md) | Where each part of the code is, and the rules for changing it |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Building, the test suites and pull requests |
| [CHANGELOG.md](CHANGELOG.md) | What changed |
| [testdata/etcli-zig/SOURCE](testdata/etcli-zig/SOURCE) | Which etcli-zig commit the agreement tests were taken from, and how they were made |

## License

MIT; see [LICENSE](LICENSE).
