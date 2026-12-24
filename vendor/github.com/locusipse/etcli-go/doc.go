// Package etcli parses a program's command line against a tree of commands,
// flags, positionals and flag groups, and renders help and error lines for
// it. It is the Go sibling of etcli-zig and etcli-cpp and has the same shape as
// both. Its help and error output is tested byte for byte against etcli-zig's.
//
// A program declares its tree as Go values (Cmd, Flag, Positional,
// FlagGroup) and gives each command a handler made with Handle, whose
// argument is a struct of the program's own with one field per flag and
// positional. Go cannot check a tree when it compiles, so Check reports every
// defect of the tree in one test, and Run panics with the same report when a
// tree that fails it reaches a running program.
//
//	var root = etcli.Cmd{
//		Name: "tool",
//		Cmds: []etcli.Cmd{{
//			Name: "greet",
//			Desc: "Print a greeting",
//			Flags: []etcli.Flag{
//				{Long: "--times", Kind: etcli.Int, Default: int64(1)},
//			},
//			Positionals: []etcli.Positional{{Name: "name"}},
//			Run: etcli.Handle(func(ctx context.Context, a *greetArgs) error {
//				...
//			}),
//		}},
//	}
//
// The entry points are Parse (result mode), Dispatch (callback mode), Run
// (the runner: built-in --version and --about, the environment fallback,
// deprecation warnings, colour and exit codes) and Main (Run on the process).
// WriteHelp, FormatError and WithEnv serve a program that calls Parse itself.
// WriteCompletion writes a bash, zsh or fish completion script, and
// Options.Completion adds a completion built-in to Run.
//
// Man pages and the command schema are not in this package yet. The package
// imports only the Go standard library.
package etcli
