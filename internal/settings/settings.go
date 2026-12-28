// Package settings holds what a person can set for Planar on this machine: the
// file config.toml of Planar's home, the environment variables that override
// it, and the checks of both.
package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FileName is the settings file in Planar's home.
const FileName = "config.toml"

// Format names the shape of the documents List and Check give.
const Format = "config.v1"

// Explorer names the program of the web page.
const (
	Explorer    = "explorer"
	explorerEnv = "PLANAR_EXPLORER"
	// InstalledExplorer is set by what installed Planar: the program to use
	// when neither PLANAR_EXPLORER nor the settings file names one.
	InstalledExplorer = "PLANAR_INSTALLED_EXPLORER"
)

// Allowed says which values a setting takes.
type Allowed struct {
	Note string `json:"note,omitempty"`
}

type setting struct {
	name, kind, standard string
	env                  string // the variable that overrides the file
	installed            string // the variable the file overrides
	allowed              Allowed
	widens               string // what it widens; "" when it widens nothing
}

// all are the settings. An empty default of a program means it is looked for.
var all = []setting{
	{name: Explorer, kind: "program", env: explorerEnv, installed: InstalledExplorer, allowed: Allowed{Note: "an absolute path of a program"},
		widens: "it is a program Planar runs, with your environment"},
}

func find(name string) (setting, error) {
	for _, s := range all {
		if s.name == name {
			return s, nil
		}
	}
	return setting{}, fmt.Errorf("there is no setting %q", name)
}

// check refuses a value the settings file may not hold.
func (s setting) check(value string) error {
	info, err := os.Stat(value)
	if strings.ContainsFunc(value, unicode.IsControl) || !utf8.ValidString(value) || !filepath.IsAbs(value) || err != nil ||
		!info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("%s takes %s, not %q", s.name, s.allowed.Note, value)
	}
	return nil
}

// A Settings reads the settings of one home, with the environment that lookup
// gives.
type Settings struct {
	Home   string
	Lookup func(string) (string, bool)
}

func (t Settings) path() string { return filepath.Join(t.Home, FileName) }

// fromEnv is the value the environment gives. An empty variable is not set.
func (t Settings) fromEnv(s setting) (string, bool) {
	value, _ := t.Lookup(s.env)
	return value, value != ""
}

// fromInstall is the installed default, "" when there is none.
func (t Settings) fromInstall(s setting) string {
	value, _ := t.Lookup(s.installed)
	return value
}

// Value is the value of a setting in the file, checked; "" when the file does
// not set it. The environment is the caller's to read first.
func (t Settings) Value(name string) (string, error) {
	s, err := find(name)
	if err != nil {
		return "", err
	}
	f, err := load(t.path())
	if err != nil {
		return "", err
	}
	e, set := f.entries[name]
	if !set {
		return "", nil
	}
	if err := s.check(e.value); err != nil {
		return "", fmt.Errorf("%s: %w; see planar config check", t.path(), err)
	}
	return e.value, nil
}

// An Entry is one setting as it is now.
type Entry struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Default string `json:"default"`
	Value   string `json:"value"`
	Source  string `json:"source"` // default, installed, file or env
	Env     string `json:"env"`
	// InstalledEnv names the variable of an installed default.
	InstalledEnv string  `json:"installed_env,omitempty"`
	Allowed      Allowed `json:"allowed"`
	Widens       bool    `json:"widens"`
}

// A Listing is every setting of the home.
type Listing struct {
	Format   string  `json:"format"`
	File     string  `json:"file"`
	Settings []Entry `json:"settings"`
}

// List gives every setting, its value and where that is set.
func (t Settings) List() (Listing, error) {
	listing := Listing{Format: Format, File: t.path()}
	f, err := load(listing.File)
	if err != nil {
		return listing, err
	}
	for _, s := range all {
		entry := Entry{Name: s.name, Kind: s.kind, Default: s.standard, Value: s.standard, Source: "default",
			Env: s.env, InstalledEnv: s.installed, Allowed: s.allowed, Widens: s.widens != ""}
		if value := t.fromInstall(s); value != "" {
			entry.Value, entry.Source = value, "installed"
		}
		if e, set := f.entries[s.name]; set {
			entry.Value, entry.Source = e.value, "file"
		}
		if value, set := t.fromEnv(s); set {
			entry.Value, entry.Source = value, "env"
		}
		listing.Settings = append(listing.Settings, entry)
	}
	return listing, nil
}

// A Problem is a value that is refused.
type Problem struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	Problem string `json:"problem"`
}

// A Report is what Check found.
type Report struct {
	Format   string    `json:"format"`
	File     string    `json:"file"`
	Problems []Problem `json:"problems"`
	// Unknown are keys of the file that are no setting. They are kept.
	Unknown []string `json:"unknown"`
}

// Check checks every value of the file and of the environment, which may name
// a program on PATH.
func (t Settings) Check() (Report, error) {
	report := Report{Format: Format, File: t.path(), Problems: []Problem{}, Unknown: []string{}}
	f, err := load(report.File)
	if err != nil {
		return report, err
	}
	for _, s := range all {
		// An installed default is used only when nothing of the person's
		// stands above it.
		_, inFile := f.entries[s.name]
		_, inEnv := t.fromEnv(s)
		if value := t.fromInstall(s); value != "" && !inFile && !inEnv {
			if _, err := exec.LookPath(value); err != nil {
				report.Problems = append(report.Problems, Problem{s.name, "installed",
					fmt.Sprintf("%s names %q, which is not a program that can be run", s.installed, value)})
			}
		}
		if e, set := f.entries[s.name]; set {
			if err := s.check(e.value); err != nil {
				report.Problems = append(report.Problems, Problem{s.name, "file", err.Error()})
			}
		}
		if value, set := t.fromEnv(s); set {
			if _, err := exec.LookPath(value); err != nil {
				report.Problems = append(report.Problems, Problem{s.name, "env",
					fmt.Sprintf("%s names %q, which is not a program that can be run", s.env, value)})
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(f.entries)) {
		if _, err := find(name); err != nil {
			report.Unknown = append(report.Unknown, name)
		}
	}
	return report, nil
}

// quote is a value without control characters as a TOML string.
func quote(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

// A Change is one value that was checked and is not written yet.
type Change struct {
	Name, Value string
	// Widens says what the setting widens, "" when it widens nothing: a
	// person has to agree to such a change.
	Widens string
	// Overridden names the variable that is set and wins over the file.
	Overridden string

	path  string
	unset bool
	// Line is what an unset removes, a comment on that line with it.
	Line string
}

// Prepare checks a value and writes nothing.
func (t Settings) Prepare(name, value string) (Change, error) {
	s, err := find(name)
	if err != nil {
		return Change{}, err
	}
	if err := s.check(value); err != nil {
		return Change{}, err
	}
	c := Change{Name: name, Value: value, Widens: s.widens, path: t.path()}
	if _, set := t.fromEnv(s); set {
		c.Overridden = s.env
	}
	// What would stop the write is found now, before anyone is asked.
	if _, _, err := c.next(); err != nil {
		return Change{}, err
	}
	return c, nil
}

// Unset checks that a setting can be taken out of the file and writes nothing.
// set is false when the file does not set it.
func (t Settings) Unset(name string) (change Change, set bool, err error) {
	s, err := find(name)
	if err != nil {
		return Change{}, false, err
	}
	c := Change{Name: name, Widens: s.widens, path: t.path(), unset: true}
	if _, overridden := t.fromEnv(s); overridden {
		c.Overridden = s.env
	}
	f, err := load(c.path)
	if err != nil {
		return Change{}, false, err
	}
	if _, set = f.entries[name]; !set {
		return c, false, nil
	}
	c.Line = f.line(name)
	if _, _, err := c.next(); err != nil {
		return Change{}, false, err
	}
	return c, true, nil
}

// next is the file the change writes, which for a link is where it leads, and
// what it then holds.
func (c Change) next() (string, []byte, error) {
	path, err := target(c.path)
	if err != nil {
		return "", nil, err
	}
	f, err := load(path)
	if err != nil {
		return "", nil, err
	}
	if c.unset {
		data, err := f.unset(c.Name)
		return path, data, err
	}
	data, err := f.set(c.Name, quote(c.Value))
	return path, data, err
}

// Write writes the change and returns the file.
func (c Change) Write() (string, error) {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return "", err
	}
	path, err := target(c.path)
	if err != nil {
		return "", err
	}
	unlock, err := lock(path)
	if err != nil {
		return "", err
	}
	defer unlock()
	path, data, err := c.next()
	if err != nil {
		return "", err
	}
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.Write(data)
	err = errors.Join(err, temporary.Chmod(mode), temporary.Sync(), temporary.Close())
	if err != nil {
		return "", err
	}
	return c.path, os.Rename(temporary.Name(), path)
}
