package ledger

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/locusipse/planar/internal/store"
)

// env is an Env in a new folder holding a file, a link to nothing and a loop.
func env(t *testing.T) *Env {
	t.Helper()
	root, err := realPath(t.TempDir())
	must(t, err)
	must(t, os.WriteFile(filepath.Join(root, "file"), nil, 0o600))
	must(t, os.Symlink("nowhere", filepath.Join(root, "dang")))
	must(t, os.Symlink("loop", filepath.Join(root, "loop")))
	return &Env{Cwd: root}
}

func TestPathErrorNames(t *testing.T) {
	e := env(t)
	named := func(s string) *string { return &s }
	cases := []struct {
		at   Location
		name string
	}{
		{Location{Ledger: named("file/x")}, "LedgerNotFound"},
		{Location{Directory: named("file/x")}, "NotDir"},
		{Location{Directory: named("dang")}, "NotDir"},
		{Location{Directory: named("dang/x")}, "NotDir"},
		{Location{Database: named("dang/x")}, "NotDir"},
		{Location{Directory: named("loop")}, "SymLinkLoop"},
		{Location{Database: named("loop")}, "SymLinkLoop"},
		{Location{Ledger: named("loop")}, "SymLinkLoop"},
		{Location{Directory: named("/")}, "BadPathName"},
		{Location{Database: named("/planar-test.db")}, "BadPathName"},
	}
	// Only macOS refuses a name that is not UTF-8.
	if runtime.GOOS == "darwin" {
		cases = append(cases, struct {
			at   Location
			name string
		}{Location{Directory: named("\xff")}, "BadPathName"})
	}
	for _, c := range cases {
		_, err := e.List(c.at, false)
		if err == nil || ErrorName(err) != c.name {
			t.Errorf("%+v: %v, want %s", c.at, err, c.name)
		}
	}
	// The pending receipts' directory is made the same way.
	must(t, os.Mkdir(filepath.Join(e.Cwd, "l"), 0o700))
	must(t, os.Symlink("../nowhere", filepath.Join(e.Cwd, "l", "pending")))
	if _, err := e.List(Location{Directory: named("l")}, false); err == nil || ErrorName(err) != "NotDir" {
		t.Errorf("pending: %v", err)
	}
	if err := store.MkdirAll(filepath.Join(e.Cwd, "dang"), 0o700); ErrorName(err) != "NotDir" {
		t.Errorf("MkdirAll: %v", err)
	}
}

// A database named through links that end at nothing is created where they
// lead.
func TestLinkToNothing(t *testing.T) {
	e := env(t)
	must(t, os.MkdirAll(filepath.Join(e.Cwd, "r", "s"), 0o700))
	must(t, os.Symlink("r/s", filepath.Join(e.Cwd, "into")))
	for link, c := range map[string]struct{ to, target string }{
		"relative": {"made", "made"},
		"chain":    {"next", "end"},
		"absolute": {e.Cwd + "/abs", "abs"},
		"dotdot":   {"into/../t", "r/t"},
		"missing":  {e.Cwd + "/gone/../back", "back"},
	} {
		if link == "chain" {
			must(t, os.Symlink("end", filepath.Join(e.Cwd, "next")))
		}
		must(t, os.Symlink(c.to, filepath.Join(e.Cwd, link)))
		if _, err := e.List(Location{Database: &link}, false); err != nil {
			t.Errorf("%s: %v", link, err)
		}
		if _, err := os.Stat(filepath.Join(e.Cwd, c.target)); err != nil {
			t.Errorf("%s: %v", link, err)
		}
	}
}

func TestReadOnlyDatabase(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes any file")
	}
	e := env(t)
	name := "db"
	_, err := e.List(Location{Database: &name}, false)
	must(t, err)
	must(t, os.Chmod(filepath.Join(e.Cwd, name), 0o400))
	_, err = e.List(Location{Database: &name}, false)
	var database *store.DatabaseError
	if !errors.As(err, &database) || database.Message != "attempt to write a readonly database" {
		t.Errorf("read-only: %v", err)
	}
}
