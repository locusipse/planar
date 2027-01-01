// Command planar is the work ledger's command line.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/locusipse/etcli-go"

	"github.com/locusipse/planar/internal/ledger"
	"github.com/locusipse/planar/internal/store"
)

// version is the release this program belongs to.
const version = "0.2.1"

func main() {
	startUmask = syscall.Umask(0o077)
	// A closed pipe is a failed write, reported like any other. Catching the
	// signal, unlike ignoring it, leaves child processes their default.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(run(os.Args, os.LookupEnv, os.Stdout, os.Stderr))
}

// startUmask is the umask planar was started with, for a program it hands the
// terminal to; -1 when planar has not changed it.
var startUmask = -1

// run runs one command line and returns the exit code: 0 on success, help and
// version; 2 for an invalid command line; 1 when the command fails.
func run(argv []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	cwd, err := currentDirectory()
	if err != nil {
		report(stderr, err)
		return 1
	}
	if len(argv) == 2 && argv[1] == "--version" {
		if _, err := io.WriteString(stdout, "planar "+version+"\n"); err != nil {
			return unwritten(stderr)
		}
		return 0
	}
	out := bufio.NewWriter(stdout)
	c := &cli{
		env: &ledger.Env{Cwd: cwd, Stderr: stderr, Lookup: lookup}, out: out, stdout: stdout,
		ledgerFlag: slices.ContainsFunc(argv, isLedgerFlag),
	}
	root := c.root()
	code := etcli.Run(context.Background(), root, etcli.Options{
		Args:      plainIntegers(root, argv),
		Stdout:    helpWriter{out},
		Stderr:    stderr,
		LookupEnv: lookup,
		Color:     etcli.Never,
		OnHandlerError: func(err error, w io.Writer) (int, bool) {
			var ended *exitError
			if errors.As(err, &ended) {
				if ended.said != "" {
					io.WriteString(w, "error: "+ended.said+"\n")
				}
				return ended.code, true
			}
			report(w, err)
			return 1, true
		},
	})
	if err := out.Flush(); err != nil && code == 0 {
		return unwritten(stderr)
	}
	return code
}

// unwritten reports output that was lost after the command itself was done,
// which, unlike a failed command, is not named as planar's.
func unwritten(stderr io.Writer) int {
	io.WriteString(stderr, "error: WriteFailed\n")
	return 1
}

// separated matches a whole number written with digit separators.
var separated = regexp.MustCompile(`^[+-]?[0-9][0-9_]*_[0-9_]*[0-9]$`)

// plainIntegers drops the digit separators, as in 1_000, from the values of
// integer flags and arguments, which etcli-go refuses. A value that stays
// invalid without them is left as typed, for the error to show.
func plainIntegers(root etcli.Cmd, argv []string) []string {
	args := slices.Clone(argv)
	for {
		bad := invalidValue(root, args)
		if bad == nil || !separated.MatchString(bad.Arg) || !replaceValue(root, args, bad) {
			return args
		}
	}
}

// invalidValue is the refusal of a value in args, or nil.
func invalidValue(root etcli.Cmd, args []string) *etcli.ParseError {
	_, err := etcli.Parse(root, args)
	var refused *etcli.ParseError
	if errors.As(err, &refused) && refused.Kind == etcli.InvalidValue {
		return refused
	}
	return nil
}

// replaceValue rewrites in args the value that bad refused. The same text may
// also be given to a text flag: only the right one changes what is refused.
func replaceValue(root etcli.Cmd, args []string, bad *etcli.ParseError) bool {
	for i := 1; i < len(args); i++ {
		head, found := strings.CutSuffix(args[i], bad.Arg)
		if !found || head != "" && !strings.HasSuffix(head, "=") {
			continue
		}
		typed := args[i]
		args[i] = head + strings.ReplaceAll(bad.Arg, "_", "")
		if next := invalidValue(root, args); next == nil || next.Flag != bad.Flag || next.Positional != bad.Positional {
			return true
		}
		args[i] = typed
	}
	return false
}

// currentDirectory is the physical current directory: $PWD may name it through
// a symbolic link. One that has been removed is refused.
func currentDirectory() (string, error) {
	cwd, err := syscall.Getwd()
	if err == nil {
		// macOS still names a removed directory.
		_, err = os.Stat(cwd)
	}
	if errors.Is(err, syscall.ENOENT) {
		return "", store.Error("CurrentDirUnlinked")
	}
	return cwd, err
}

// report writes the lines of a failed command. A failure of the database has
// its message on a line before its name.
func report(w io.Writer, err error) {
	var database *store.DatabaseError
	if errors.As(err, &database) {
		io.WriteString(w, "error: planar: "+database.Message+"\n")
	}
	var held *ledger.HeldError
	if errors.As(err, &held) {
		io.WriteString(w, "error: planar: "+safe(held.Path)+" is held by project "+named(held.By.ID, held.By.Name)+"\n")
	}
	var explorer *explorerError
	if errors.As(err, &explorer) {
		io.WriteString(w, "error: planar: "+explorer.why+"\n")
	}
	name := ledger.ErrorName(err)
	if errors.Is(err, syscall.EPIPE) {
		name = "WriteFailed"
	}
	io.WriteString(w, "error: planar: "+name+"\n")
}

// helpWriter words the environment line of a help page as planar always has.
type helpWriter struct{ w io.Writer }

func (h helpWriter) Write(page []byte) (int, error) {
	_, err := h.w.Write(bytes.Replace(page,
		[]byte("Run fallback for --ledger; Parse/Dispatch env-unaware\n"),
		[]byte("cli.run fallback for --ledger; parse/dispatch env-unaware\n"), 1))
	return len(page), err
}
