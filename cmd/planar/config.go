// planar config: lists, sets and checks what a person can set for Planar on
// this machine. It opens no ledger.

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"unicode"
	"unsafe"

	"github.com/locusipse/etcli-go"

	"github.com/locusipse/planar/internal/ledger"
	"github.com/locusipse/planar/internal/settings"
)

// Exit codes of config beside 0 and 2. 2 says that the command line is wrong,
// so a file that cannot be used is exitRefused.
const (
	exitRefused = 1
	exitPerson  = 4 // only a person at a terminal does this
)

// An exitError ends a command with a code of its own, after what it says.
type exitError struct {
	code int
	said string
}

func (e *exitError) Error() string { return e.said }

// person returns where a person can be asked, or nil when nobody is there.
// Tests replace it.
var person = func() io.Reader {
	if isTerminal(os.Stdin) && isTerminal(os.Stderr) {
		return os.Stdin
	}
	return nil
}

// isTerminal reports whether f is a terminal: only one has terminal settings
// to read.
func isTerminal(f *os.File) bool {
	var state syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(termiosRequest), uintptr(unsafe.Pointer(&state)))
	return errno == 0
}

type configArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
}

type configSetArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Name, Value                 string
}

type configUnsetArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Name                        string
}

// config is the command and its subcommands.
func (c *cli) config() etcli.Cmd {
	return etcli.Cmd{
		Name: "config", Desc: "List, set, unset and check what can be set for Planar on this machine",
		LongDesc: "List, set, unset and check what can be set for Planar on this machine: config.toml in\n" +
			"Planar's home, which an environment variable overrides. Exit codes: 0 done, 1 a value\n" +
			"is refused or the file cannot be used, 2 bad usage, 4 the setting widens what a run may\n" +
			"do and there is no person at a terminal.",
		Cmds: []etcli.Cmd{
			leaf(c.configList, etcli.Cmd{Name: "list", Desc: "Every setting, its value and where that is set"}),
			leaf(c.configSet, etcli.Cmd{
				Name: "set", Desc: "Check a value, then write it",
				Positionals: []etcli.Positional{
					{Name: "name", Desc: "The setting"},
					{Name: "value", Desc: "Its value"},
				},
			}),
			leaf(c.configUnset, etcli.Cmd{
				Name: "unset", Desc: "Return a setting to its default by removing its line",
				Positionals: []etcli.Positional{{Name: "name", Desc: "The setting"}},
			}),
			leaf(c.configCheck, etcli.Cmd{Name: "check", Desc: "Check every value of the file and the environment"}),
		},
	}
}

// settings are those of the home. A named ledger is refused.
func (c *cli) settings(directory, database, named *string) (settings.Settings, error) {
	if directory != nil || database != nil || named != nil && c.ledgerFlag {
		return settings.Settings{}, ledger.ErrLedgerNotAllowed
	}
	home, err := c.env.Home()
	return settings.Settings{Home: home, Lookup: c.env.Lookup}, err
}

func unchanged(err error) error {
	return &exitError{exitRefused, "planar: " + err.Error() + "; nothing was changed"}
}

func (c *cli) indented(document any) error {
	encoder := json.NewEncoder(c.out)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(document)
}

func (c *cli) configList(a *configArgs) error {
	s, err := c.settings(a.Directory, a.Database, a.Ledger)
	if err != nil {
		return err
	}
	listing, err := s.List()
	if err != nil {
		return unchanged(err)
	}
	if a.Json {
		return c.indented(listing)
	}
	fmt.Fprintln(c.out, "file:", safe(listing.File))
	w := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tVALUE\tSOURCE\tDEFAULT\tWIDENS\tALLOWED")
	for _, e := range listing.Settings {
		widens, source := "no", e.Source
		if e.Widens {
			widens = "yes"
		}
		switch source {
		case "env":
			source += " " + e.Env
		case "installed":
			source += " " + e.InstalledEnv
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", e.Name, shown(e.Value), source, shown(e.Default), widens, e.Allowed.Note)
	}
	return w.Flush()
}

func (c *cli) configCheck(a *configArgs) error {
	s, err := c.settings(a.Directory, a.Database, a.Ledger)
	if err != nil {
		return err
	}
	report, err := s.Check()
	if err != nil {
		return unchanged(err)
	}
	if a.Json {
		if err := c.indented(report); err != nil {
			return err
		}
	} else {
		for _, p := range report.Problems {
			fmt.Fprintf(c.out, "refused (%s): %s\n", p.Source, p.Problem)
		}
		for _, name := range report.Unknown {
			fmt.Fprintf(c.out, "not a setting, left alone: %s\n", safe(name))
		}
		if len(report.Problems) == 0 {
			fmt.Fprintln(c.out, "the settings are sound")
		}
	}
	if len(report.Problems) > 0 {
		return &exitError{code: exitRefused}
	}
	return nil
}

func (c *cli) configSet(a *configSetArgs) error {
	if a.Json {
		return &exitError{2, "planar: config set takes no --json"}
	}
	s, err := c.settings(a.Directory, a.Database, a.Ledger)
	if err != nil {
		return err
	}
	change, err := s.Prepare(a.Name, a.Value)
	if err != nil {
		return unchanged(err)
	}
	path, err := c.make(change, "set "+change.Name+" "+shellWord(change.Value), fmt.Sprintf("Set it to %q?", change.Value))
	if err != nil {
		return err
	}
	fmt.Fprintf(c.out, "set %s = %s in %s\n", change.Name, shown(change.Value), safe(path))
	c.overridden(change)
	return nil
}

func (c *cli) configUnset(a *configUnsetArgs) error {
	if a.Json {
		return &exitError{2, "planar: config unset takes no --json"}
	}
	s, err := c.settings(a.Directory, a.Database, a.Ledger)
	if err != nil {
		return err
	}
	change, set, err := s.Unset(a.Name)
	if err != nil {
		return unchanged(err)
	}
	if !set {
		fmt.Fprintf(c.out, "%s is not set in %s; nothing was changed\n", change.Name, safe(filepath.Join(s.Home, settings.FileName)))
		return nil
	}
	path, err := c.make(change, "unset "+change.Name, fmt.Sprintf("Remove the line %q, with any comment on it?", change.Line))
	if err != nil {
		return err
	}
	fmt.Fprintf(c.out, "unset %s in %s\nremoved the line, with any comment on it: %s\n", change.Name, safe(path), shown(change.Line))
	c.overridden(change)
	return nil
}

// make writes a change, after a person has agreed to one that widens what a
// run may do. words is what that person types to make it.
func (c *cli) make(change settings.Change, words, question string) (string, error) {
	if change.Widens != "" {
		in := person()
		if in == nil {
			return "", &exitError{exitPerson, fmt.Sprintf("planar: %s widens what a run may do (%s), so only a person at a terminal sets it; nothing was changed.\n"+
				"Ask the person to run, in a terminal: planar config %s", change.Name, change.Widens, words)}
		}
		fmt.Fprintf(c.env.Stderr, "%s widens what a run may do: %s.\n%s Type yes: ", change.Name, change.Widens, question)
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if strings.TrimSpace(answer) != "yes" {
			return "", &exitError{exitRefused, "planar: not agreed; nothing was changed"}
		}
	}
	path, err := change.Write()
	if err != nil {
		return "", unchanged(err)
	}
	return path, nil
}

func (c *cli) overridden(change settings.Change) {
	if change.Overridden != "" {
		fmt.Fprintf(c.env.Stderr, "planar: %s is set and wins over the file\n", change.Overridden)
	}
}

// shown is a value as a table shows it.
func shown(value string) string {
	if value == "" {
		return "-"
	}
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(value)
	}
	return value
}

// shellWord is a value as a person can type it.
func shellWord(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t\"'\\$`&|;<>()*?[]{}#!~") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
