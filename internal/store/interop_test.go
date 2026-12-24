package store

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// PLANAR_ORACLE names a released planar executable. The tests that compare
// with it are skipped without one. They run it with an empty home folder and
// only ledgers in temporary folders.
func oracle(t *testing.T) func(file string, args ...string) string {
	t.Helper()
	binary := os.Getenv("PLANAR_ORACLE")
	if binary == "" {
		t.Skip("PLANAR_ORACLE is not set")
	}
	home := t.TempDir()
	return func(file string, args ...string) string {
		t.Helper()
		command := exec.Command(binary, append([]string{"--database", file, "--json"}, args...)...)
		command.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		command.Dir = home
		out, err := command.Output()
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("oracle %v: %s", args, exit.Stderr)
		}
		must(t, err)
		return string(out)
	}
}

var made = regexp.MustCompile(`"(at|exported)":"[^"]*"`)

// parsed compares what two documents say. The released program writes again
// the documents it prints, so their string escapes differ from SQLite's.
func parsed(t *testing.T, got, want string) {
	t.Helper()
	decode := func(s string) map[string]any {
		var m map[string]any
		must(t, json.Unmarshal([]byte(s), &m))
		delete(m, "at")
		return m
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Errorf("documents differ:\n%s\n%s", got, want)
	}
}

// same compares two documents byte for byte, leaving out the time each was
// made and the final line break.
func same(t *testing.T, got, want string) {
	t.Helper()
	clean := func(s string) string { return made.ReplaceAllString(strings.TrimSuffix(s, "\n"), `"$1":""`) }
	if clean(got) != clean(want) {
		t.Errorf("documents differ:\n%s\n%s", got, want)
	}
}

// older reverts the newest migration, which released programs do not have
// and so refuse, leaving the schema they read and write.
func older(t *testing.T, file string) {
	t.Helper()
	l, err := Open(file, true)
	must(t, err)
	must(t, l.Commit())
	must(t, l.Close())
}

// fill has the released program write a ledger with every table in use.
func fill(t *testing.T, run func(string, ...string) string, file string) {
	t.Helper()
	run(file, "new", "one é \"<>\"", "--next", "n", "--repo", "/r/é", "--pr", "https://example.invalid/1")
	run(file, "new", "two", "--next", "n")
	run(file, "new", "three", "--next", "n")
	run(file, "claim", "1", "--holder", "h")
	run(file, "link", "2", "docs/a.md", "--kind", "doc")
	run(file, "blocked-by", "2", "1")
	run(file, "part-of", "3", "--parent", "2")
	run(file, "record-commit", "--repo", "/r", "--commit", "abcdef0123456789", "--subject", "s")
	run(file, "event", "said", "--item", "2")
	run(file, "fact", "set", "k", "v", "--source", "a")
	run(file, "fact", "set", "k", "w", "--source", "b", "--observed")
}

func compare(t *testing.T, run func(string, ...string) string, l *Ledger, file string) {
	t.Helper()
	list, err := l.List(true)
	must(t, err)
	history, err := l.History(nil, false)
	must(t, err)
	facts, err := l.Facts("", false)
	must(t, err)
	must(t, l.Commit())
	must(t, l.Close())
	older(t, file)
	parsed(t, list, run(file, "list", "--all"))
	parsed(t, history, run(file, "history"))
	parsed(t, `{"facts":`+facts+`}`, run(file, "facts"))
}

func TestReadsReleasedLedger(t *testing.T) {
	run := oracle(t)
	file := filepath.Join(t.TempDir(), "ledger.db")
	fill(t, run, file)
	other := filepath.Join(t.TempDir(), "other.db")
	var home string
	must(t, json.Unmarshal([]byte(run(other, "home")), &home))
	packet := filepath.Join(t.TempDir(), "packet.json")
	run(file, "transfer", "3", "--to", home, "--out", packet)

	l := open(t, file)
	// The same packet, but for the receipt the released program drew.
	stored, err := l.DeparturePacket("3")
	must(t, err)
	written, err := os.ReadFile(packet)
	must(t, err)
	if stored+"\n" != string(written) {
		t.Errorf("stored packet %s", stored)
	}
	export, err := l.Export()
	must(t, err)
	resolved, err := filepath.EvalSymlinks(file)
	must(t, err)
	orient, err := l.Orient(resolved, 10)
	must(t, err)
	must(t, l.Commit())
	must(t, l.Close())
	older(t, file)
	// orient adds drift to the document after the query.
	oriented := run(file, "orient", "--offline", "--no-scan")
	if before, _, found := strings.Cut(oriented, `,"drift":`); !found {
		t.Errorf("orient = %s", oriented)
	} else {
		parsed(t, orient, before+"}")
	}
	out := filepath.Join(t.TempDir(), "export.json")
	run(file, "export", "--out", out)
	released, err := os.ReadFile(out)
	must(t, err)
	same(t, export, string(released))
	compare(t, run, open(t, file), file)
}

func TestReleasedReadsOurLedger(t *testing.T) {
	run := oracle(t)
	ours, theirs := create(t), filepath.Join(t.TempDir(), "ledger.db")
	run(theirs, "list")
	older(t, ours)
	a, err := connect(ours)
	must(t, err)
	b, err := connect(theirs)
	must(t, err)
	for _, query := range []string{schemaQuery, historyQuery, "PRAGMA user_version", "PRAGMA application_id", "PRAGMA page_size", "PRAGMA auto_vacuum", "PRAGMA encoding"} {
		if got, want := value(t, a, query), value(t, b, query); got != want {
			t.Errorf("%s:\n%s\n%s", query, got, want)
		}
	}
	must(t, a.Close())
	must(t, b.Close())
	a = open(t, ours)
	newItem(t, a, "ours é", "/é")
	must(t, a.SetFact("k", "s", "v", false))
	must(t, a.Commit())
	must(t, a.Close())
	older(t, ours)
	run(ours, "new", "theirs", "--next", "n")
	compare(t, run, open(t, ours), ours)
}

func TestUpgradesLegacyAsReleased(t *testing.T) {
	run := oracle(t)
	ours, theirs := legacy(t, ""), legacy(t, "")
	upgraded := open(t, ours)
	must(t, upgraded.Commit())
	must(t, upgraded.Close())
	older(t, ours)
	a, err := connect(ours)
	must(t, err)
	defer a.Close()
	run(theirs, "list")
	b, err := connect(theirs)
	must(t, err)
	defer b.Close()
	for _, query := range []string{schemaQuery, historyQuery, "PRAGMA user_version", "PRAGMA application_id"} {
		if got, want := value(t, a, query), value(t, b, query); got != want {
			t.Errorf("%s:\n%s\n%s", query, got, want)
		}
	}
	x, err := a.Export()
	must(t, err)
	y, err := b.Export()
	must(t, err)
	same(t, x, y)
}

// waits checks that action blocks until release is called.
func waits(t *testing.T, action func() error, release func()) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- action() }()
	select {
	case err := <-done:
		release()
		t.Fatalf("did not wait for the lock: %v", err)
	case <-time.After(700 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(20 * time.Second):
		t.Fatal("still waiting after the lock was released")
	}
}

func TestReleasedWaitsForOurLock(t *testing.T) {
	run := oracle(t)
	file := create(t)
	older(t, file)
	l, err := connect(file)
	must(t, err)
	must(t, l.Begin(true))
	waits(t, func() error { run(file, "list"); return nil }, func() {
		must(t, l.Commit())
		must(t, l.Close())
	})
}

// hold starts a process that runs script with SQLite's C library and keeps
// its transaction until the returned function is called.
func hold(t *testing.T, file, script string) func() {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	command := exec.Command(python, "-I", "-c", `
import sqlite3, sys
db = sqlite3.connect(sys.argv[1], isolation_level=None)
for statement in sys.argv[2].split(";"):
    db.execute(statement).fetchall()
print("held", flush=True)
sys.stdin.readline()
db.execute("COMMIT")
`, file, script)
	command.Stderr = os.Stderr
	in, err := command.StdinPipe()
	must(t, err)
	out, err := command.StdoutPipe()
	must(t, err)
	must(t, command.Start())
	released := false
	release := func() {
		if !released {
			released = true
			io.WriteString(in, "\n")
			must(t, command.Wait())
		}
	}
	t.Cleanup(release)
	_, err = bufio.NewReader(out).ReadString('\n')
	must(t, err)
	return release
}

func TestWaitsForCWriter(t *testing.T) {
	file := create(t)
	release := hold(t, file, "BEGIN IMMEDIATE")
	waits(t, func() error {
		l, err := Open(file, false)
		if err != nil {
			return err
		}
		return l.Close()
	}, release)
}

func TestCommitWaitsForCReader(t *testing.T) {
	file := create(t)
	release := hold(t, file, "BEGIN; SELECT count(*) FROM facts")
	l := open(t, file)
	must(t, l.SetFact("k", "s", "v", false))
	waits(t, l.Commit, release)
}
