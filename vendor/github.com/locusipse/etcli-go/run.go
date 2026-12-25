package etcli

import (
	"context"
	"fmt"
	"io"
	"os"
)

// ColorMode decides whether Run colours help.
type ColorMode int

// The colour modes. Auto, the zero value, colours help when StdoutTTY is true
// and NO_COLOR is not set; Always and Never force the decision.
const (
	Auto ColorMode = iota
	Always
	Never
)

// ExitCodes are the exit codes Run returns. A field left at zero takes its
// default: 0 for Success, 2 for ParseError and 1 for HandlerError.
type ExitCodes struct {
	// Success is returned when a handler, help, version or about finished.
	Success int
	// ParseError is returned when parsing failed.
	ParseError int
	// HandlerError is returned when a handler failed and OnHandlerError did
	// not give a code.
	HandlerError int
}

func (e ExitCodes) parseError() int {
	if e.ParseError == 0 {
		return 2
	}
	return e.ParseError
}

func (e ExitCodes) handlerError() int {
	if e.HandlerError == 0 {
		return 1
	}
	return e.HandlerError
}

// Options are the inputs and policy of Run.
type Options struct {
	// Args is the process arguments, Args[0] the program name.
	Args []string
	// Stdout receives help, version and about. Nil discards.
	Stdout io.Writer
	// Stderr receives parse errors, deprecation warnings and the default
	// handler error line. Nil discards.
	Stderr io.Writer
	// Version is the text of the version built-in. Empty means none.
	Version string
	// About is the text of the about built-in. Empty means that, with a
	// Version, it prints "<root name> <version>".
	About string
	// Completion enables the completion built-in: Run adds a command
	// "completion <bash|zsh|fish>" to the root, which writes the script to
	// Stdout. Being a command of the tree, it shows in help, is completed by
	// its own script, and reports a missing or unknown shell as a parse
	// error. A root that already has a command or alias called completion
	// keeps it and nothing is added. The word is read as a command only
	// where the parser looks for one, so a positional that spells completion
	// further down the line is a positional. Off by default. This is a
	// deliberate difference from etcli-zig, whose program writes its own
	// completion command: Go has no comptime to generate the script with.
	// See WriteCompletion for the other differences.
	Completion bool
	// ExitCodes overrides the exit codes.
	ExitCodes ExitCodes
	// OnHandlerError is called when a handler fails. It returns an exit code
	// and true, or false to use ExitCodes.HandlerError. Without it Run writes
	// "error: <err>" to Stderr.
	OnHandlerError func(error, io.Writer) (int, bool)
	// LookupEnv reads the environment for Flag.Env and NO_COLOR. Nil means
	// the environment is not read.
	LookupEnv func(string) (string, bool)
	// Color is the colour policy for help.
	Color ColorMode
	// StdoutTTY says whether Stdout is a terminal; consulted for Auto only.
	StdoutTTY bool
}

func (o *Options) useColor() bool {
	switch o.Color {
	case Never:
		return false
	case Always:
		return true
	}
	if o.LookupEnv != nil {
		if _, set := o.LookupEnv("NO_COLOR"); set {
			return false
		}
	}
	return o.StdoutTTY
}

// Run parses the command line of opts and runs the matched command's
// handler. It returns the exit code and never calls os.Exit.
//
// It first checks the tree with Check and panics with its error when the
// tree has a defect. Then, in order: a lone --version or --about (or version
// or about when the root has no command of that name) writes the text;
// the environment fallback is inserted when LookupEnv is set; and Parse
// runs. A parse error goes to Stderr with ExitCodes.ParseError. A help
// request writes help to Stdout. On a match, a deprecated leaf and each
// deprecated flag that appeared get a warning line on Stderr; then the
// handler runs, or a leaf without one writes its help. A failed write to
// Stdout or Stderr is ignored.
func Run(ctx context.Context, root Cmd, opts Options) int {
	if err := Check(root); err != nil {
		panic(err)
	}
	stdout, stderr := opts.Stdout, opts.Stderr
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	if opts.Completion && !hasCommand(&root, "completion") {
		root = withCompletion(root, stdout)
	}

	if len(opts.Args) == 2 {
		arg := opts.Args[1]
		if arg == "--version" || (arg == "version" && !hasCommand(&root, "version")) {
			if opts.Version != "" {
				fmt.Fprintf(stdout, "%s\n", opts.Version)
				return opts.ExitCodes.Success
			}
		}
		if arg == "--about" || (arg == "about" && !hasCommand(&root, "about")) {
			if opts.About != "" {
				fmt.Fprintf(stdout, "%s\n", opts.About)
				return opts.ExitCodes.Success
			}
			if opts.Version != "" {
				fmt.Fprintf(stdout, "%s %s\n", root.Name, opts.Version)
				return opts.ExitCodes.Success
			}
		}
	}

	argv := opts.Args
	if opts.LookupEnv != nil {
		argv = withEnv(&root, argv, opts.LookupEnv)
	}

	p, err := parse(&root, argv)
	if err != nil {
		_ = FormatError(stderr, err)
		return opts.ExitCodes.parseError()
	}
	if p.Help {
		_, _ = io.WriteString(stdout, helpText(&root, p.Path, HelpOptions{Color: opts.useColor()}))
		return opts.ExitCodes.Success
	}

	if p.leaf.Deprecated != nil {
		warn(stderr, p.leaf.Name, p.leaf.Deprecated)
	}
	for i := range p.flags {
		f := &p.flags[i]
		if f.Deprecated != nil && contains(p.DeprecatedFlags, f.Long) {
			warn(stderr, f.Long, f.Deprecated)
		}
	}

	if !p.leaf.Run.isSet() {
		_, _ = io.WriteString(stdout, helpText(&root, p.Path, HelpOptions{Color: opts.useColor()}))
		return opts.ExitCodes.Success
	}
	if herr := p.leaf.Run.call(ctx, p.Args); herr != nil {
		code := opts.ExitCodes.handlerError()
		if opts.OnHandlerError != nil {
			if c, ok := opts.OnHandlerError(herr, stderr); ok {
				code = c
			}
		} else {
			fmt.Fprintf(stderr, "error: %s\n", herr)
		}
		return code
	}
	return opts.ExitCodes.Success
}

// warn writes the deprecation line of a command or flag.
func warn(w io.Writer, name string, d *Deprecation) {
	line := "warning: '" + name + "' is deprecated"
	if d.Replacement != "" {
		line += "; use " + d.Replacement
	}
	if d.Message != "" {
		line += "; " + d.Message
	}
	_, _ = io.WriteString(w, line+"\n")
}

// hasCommand reports whether the root has a child with that name or alias.
func hasCommand(root *Cmd, name string) bool {
	return findChild(root, name) != nil
}

// Dispatch parses argv and acts on the result. A help request writes the
// plain help page of the path to w; a match with a handler calls it with ctx
// and returns its error unchanged; a leaf without a handler writes its help;
// a parse error is written to w as FormatError writes it and returned as a
// *ParseError. It never exits, colours help, warns about deprecation or reads
// the environment, and it does not call Check.
func Dispatch(ctx context.Context, root Cmd, argv []string, w io.Writer) error {
	p, err := parse(&root, argv)
	if err != nil {
		if werr := FormatError(w, err); werr != nil {
			return werr
		}
		return err
	}
	if p.Help || !p.leaf.Run.isSet() {
		_, werr := io.WriteString(w, helpText(&root, p.Path, HelpOptions{}))
		return werr
	}
	return p.leaf.Run.call(ctx, p.Args)
}

// Main is Run on the process: it fills what opts leaves empty from the
// process (os.Args, os.Stdout, os.Stderr, os.LookupEnv, and whether stdout is
// a terminal), calls Run with context.Background and exits with its code.
func Main(root Cmd, opts Options) {
	if opts.Args == nil {
		opts.Args = os.Args
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
		if info, err := os.Stdout.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			opts.StdoutTTY = true
		}
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if opts.LookupEnv == nil {
		opts.LookupEnv = os.LookupEnv
	}
	os.Exit(Run(context.Background(), root, opts))
}
