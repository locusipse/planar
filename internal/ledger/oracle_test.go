package ledger

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/locusipse/planar/internal/store"
	"github.com/locusipse/planar/internal/view"
)

// PLANAR_ORACLE names a released planar executable. The tests here run one
// command line with it and with this package, each on its own ledger in a
// temporary folder, and compare what they print. They are skipped without it.

var (
	stamps = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d[:-]\d\d[:-]\d\dZ`)
	uuids  = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}`)
)

type side struct {
	t      *testing.T
	oracle string // empty for this package
	dir    string // holds the side's ledger and files
}

type pair struct {
	t                *testing.T
	released, ours   *side
	root, repo, work string // work is the current directory of both
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func commitFile(t *testing.T, repo, subject string) string {
	t.Helper()
	git(t, repo, "commit", "--allow-empty", "-q", "-m", subject)
	return git(t, repo, "rev-parse", "HEAD")
}

func newPair(t *testing.T) *pair {
	t.Helper()
	binary := os.Getenv("PLANAR_ORACLE")
	if binary == "" {
		t.Skip("PLANAR_ORACLE is not set")
	}
	// As the command line does before it runs a command.
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	root, err := realPath(t.TempDir())
	must(t, err)
	for _, dir := range []string{"home", "bin", "released", "ours", "repo", "work"} {
		must(t, os.Mkdir(filepath.Join(root, dir), 0o755))
	}
	// A gh that is signed in and answers from the pull request's number.
	gh := "#!/bin/sh\ncase \"$*\" in 'auth status') exit 0;; *pull/1\\ *) echo MERGED;; *pull/2\\ *) echo CLOSED;; *pull/3\\ *) echo OPEN;; *) exit 1;; esac\n"
	must(t, os.WriteFile(filepath.Join(root, "bin", "gh"), []byte(gh), 0o755))
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("PATH", filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+name+"_NAME", "t")
		t.Setenv("GIT_"+name+"_EMAIL", "t@example.invalid")
	}
	p := &pair{t: t, root: root, repo: filepath.Join(root, "repo"), work: filepath.Join(root, "work")}
	p.released = &side{t: t, oracle: binary, dir: filepath.Join(root, "released")}
	p.ours = &side{t: t, dir: filepath.Join(root, "ours")}
	git(t, p.repo, "init", "-q", "-b", "main")
	commitFile(t, p.repo, "first")
	return p
}

// run runs one command line in work and returns everything it printed, an
// error as the line the command line prints.
func (s *side) run(work string, args []string) string {
	s.t.Helper()
	if s.oracle != "" {
		command := exec.Command(s.oracle, args...)
		command.Dir = work
		var stdout, stderr strings.Builder
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() != 1 {
			s.t.Fatalf("%v: %s", args, stderr.String())
		}
		return stdout.String() + stderr.String()
	}
	var stdout, stderr strings.Builder
	err := dispatch(&Env{Cwd: work, Stderr: &stderr}, &stdout, args)
	if err != nil {
		var database *store.DatabaseError
		if errors.As(err, &database) {
			stderr.WriteString("error: planar: " + database.Message + "\n")
		}
		stderr.WriteString("error: planar: " + ErrorName(err) + "\n")
	}
	return stdout.String() + stderr.String()
}

func (p *pair) normal(s *side, out string) string {
	out = strings.ReplaceAll(out, s.dir, "SIDE")
	return uuids.ReplaceAllString(stamps.ReplaceAllString(out, "TIME"), "UUID")
}

// same runs a command line on both sides, with {} standing for the side's
// folder and {name} for its value in vars, compares and returns both outputs.
func (p *pair) same(line ...string) (released, ours string) {
	p.t.Helper()
	return p.sameWith(nil, line...)
}

func (p *pair) sameWith(vars map[*side]string, line ...string) (released, ours string) {
	p.t.Helper()
	run := func(s *side) string {
		args := make([]string, len(line))
		for i, arg := range line {
			args[i] = strings.ReplaceAll(strings.ReplaceAll(arg, "{}", s.dir), "{v}", vars[s])
		}
		if !slices.ContainsFunc(args, func(a string) bool { return a == "--database" || a == "--ledger" || a == "--directory" }) {
			args = append(args, "--directory", s.dir+"/ledger")
		}
		return s.run(p.work, args)
	}
	released, ours = run(p.released), run(p.ours)
	if a, b := p.normal(p.released, released), p.normal(p.ours, ours); a != b {
		p.t.Errorf("%v\nreleased: %q\nours:     %q", line, a, b)
	}
	return released, ours
}

// across runs a command line with the other program on the database file that
// s wrote. A released program refuses a file with the migrations this one has
// added since, so the newest is reverted before it reads one of ours, and
// after ours has read one of its.
func (p *pair) across(s *side, database string, line ...string) string {
	p.t.Helper()
	other := p.released
	if s == p.released {
		other = p.ours
	}
	revert := func() {
		must(p.t, (&Env{Cwd: p.work}).Migrate(Location{Database: &database}, true))
	}
	if s == p.ours {
		if got := other.run(p.work, []string{"list", "--database", database}); got != "error: planar: UnknownMigration\n" {
			p.t.Errorf("the released program on a newer ledger: %q", got)
		}
		revert()
		return other.run(p.work, append(line, "--database", database))
	}
	got := other.run(p.work, append(line, "--database", database))
	revert()
	return got
}

// both is same, as text and then as JSON.
func (p *pair) both(line ...string) {
	p.t.Helper()
	p.same(line...)
	p.same(append(line, "--json")...)
}

// dispatch is a minimal command line over the package, for these tests.
func dispatch(e *Env, out *strings.Builder, args []string) error {
	flags := map[string][]string{}
	var words []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--json", "--all", "--unattached", "--offline", "--no-scan", "--clear", "--observed", "--drift", "--dry-run", "--previous-home-offline":
			flags[a] = []string{""}
		default:
			if strings.HasPrefix(a, "--") {
				flags[a] = append(flags[a], args[i+1])
				i++
			} else {
				words = append(words, a)
			}
		}
	}
	opt := func(name string) *string {
		if v := flags[name]; v != nil {
			return &v[0]
		}
		return nil
	}
	str := func(name string) string {
		if v := opt(name); v != nil {
			return *v
		}
		return ""
	}
	has := func(name string) bool { return flags[name] != nil }
	num := func(s *string) *int64 {
		if s == nil {
			return nil
		}
		n, _ := strconv.ParseInt(*s, 10, 64)
		return &n
	}
	word := func(i int) *string {
		if i < len(words) {
			return &words[i]
		}
		return nil
	}
	at := Location{Directory: opt("--directory"), Database: opt("--database"), Ledger: opt("--ledger")}
	asJSON := has("--json")
	a := store.NewWorkArgs()
	a.Holder, a.Generation, a.Note = opt("--holder"), num(opt("--generation")), opt("--note")
	a.Repos, a.PRs = flags["--repo"], flags["--pr"]
	a.Status, a.Next, a.Title = opt("--status"), opt("--next"), opt("--title")
	if s := num(opt("--seconds")); s != nil {
		a.Seconds = *s
	}
	work := func(c Command) error {
		result, err := e.Work(at, c, a)
		if err != nil {
			return err
		}
		return view.Result(out, asJSON, result)
	}
	switch c := Command(words[0]); c {
	case New:
		a.Title = word(1)
		return work(c)
	case Update, Claim, Renew, Release, Complete, Dependencies:
		a.Item = num(word(1))
		return work(c)
	case Link:
		a.Item, a.Target = num(word(1)), word(2)
		if k := opt("--kind"); k != nil {
			a.Kind = *k
		}
		return work(c)
	case Event:
		a.Summary, a.Item, a.Commit, a.Branch = word(1), num(opt("--item")), opt("--commit"), opt("--branch")
		a.Repo = opt("--repo")
		if actor := opt("--actor"); actor != nil {
			a.Actor = *actor
		}
		return work(c)
	case Home:
		return work(c)
	case BlockedBy:
		a.Item, a.TargetID, a.ExternalHome = num(word(1)), num(word(2)), str("--home")
		return work(c)
	case PartOf:
		a.Item, a.TargetID, a.Clear, a.ExternalHome = num(word(1)), num(opt("--parent")), has("--clear"), str("--home")
		return work(c)
	case Attach, Attribute:
		a.Item, a.Commit, a.Repo = num(word(1)), word(2), opt("--repo")
		if c == Attribute {
			a.Actor = str("--actor")
		}
		return work(c)
	case Transfer:
		a.Item, a.To, a.Out = num(word(1)), opt("--to"), opt("--out")
		return work(c)
	case Accept:
		a.Target = word(1)
		return work(c)
	case RecordCommit:
		result, err := e.RecordCommitted(at, str("--repo"), str("--commit"), str("--subject"), opt("--branch"))
		if err != nil {
			return err
		}
		return view.Result(out, asJSON, result)
	}
	switch words[0] {
	case "list":
		d, err := e.List(at, has("--all"))
		if err != nil {
			return err
		}
		return view.Document(out, asJSON, d)
	case "history":
		d, err := e.History(at, num(opt("--item")), has("--unattached"), str("--search"))
		if err != nil {
			return err
		}
		return view.Document(out, asJSON, d)
	case "orient":
		events := int64(10)
		if n := num(opt("--events")); n != nil {
			events = *n
		}
		d, err := e.Orient(at, OrientOptions{Offline: has("--offline"), NoScan: has("--no-scan"), Events: uint32(events)})
		if err != nil {
			return err
		}
		return view.Document(out, asJSON, d)
	case "export":
		path, err := e.Export(at, opt("--out"))
		if err != nil {
			return err
		}
		return view.Path(out, asJSON, path)
	case "import", "restore":
		if err := e.Load(at, words[1], words[0] == "restore"); err != nil {
			return err
		}
		if asJSON {
			out.WriteString("null\n")
		}
		return nil
	case "migrate":
		return e.Migrate(at, words[1] == "down")
	case "repo":
		if words[1] == "list" {
			d, err := e.RepoList(at)
			if err != nil {
				return err
			}
			return view.Document(out, asJSON, d)
		}
		change := e.RepoAdd
		if words[1] == "remove" {
			change = e.RepoRemove
		}
		clone, err := change(at, words[2])
		if err != nil {
			return err
		}
		return view.Path(out, asJSON, clone)
	case "sync":
		d, err := e.Sync(at, opt("--repo"))
		if err != nil {
			return err
		}
		return view.Document(out, asJSON, d)
	case "fact":
		var err error
		if words[1] == "set" {
			err = e.FactSet(at, words[2], words[3], str("--source"), has("--observed"))
		} else {
			err = e.FactUnset(at, words[2], str("--source"))
		}
		if err != nil {
			return err
		}
		return view.Result(out, asJSON, "null")
	case "facts":
		d, err := e.Facts(at, strings.Join(words[1:], ""), has("--drift"))
		if err != nil {
			return err
		}
		return view.Document(out, asJSON, d)
	case "setup-hooks":
		// The hook names the program that installs it; the comparison needs
		// one name.
		exe := os.Getenv("PLANAR_ORACLE")
		line, err := e.SetupHooks(at, str("--repo"), exe, has("--dry-run"))
		if err != nil {
			return err
		}
		out.WriteString(line + "\n")
		return nil
	case "capture-head":
		return e.CaptureHead(at)
	}
	return errors.New("unknown command " + words[0])
}

func TestWorkAsReleased(t *testing.T) {
	p := newPair(t)
	p.both("list")
	p.both("orient", "--offline")
	p.both("new", "one é \"<>\t", "--next", "n", "--repo", "/r/é", "--repo", "/r/é", "--pr", "https://github.com/o/r/pull/1")
	p.both("new", "Straße", "--next", "n", "--status", "blocked", "--pr", "https://github.com/o/r/pull/2", "--pr", "https://github.com/o/r/pull/3", "--pr", "https://github.com/o/r/pull/4")
	p.both("new", "three", "--next", "n")
	p.both("update", "3", "--title", "III", "--repo", "/x", "--pr", "https://example.invalid/p")
	p.both("update", "9", "--title", "x")
	p.both("claim", "1", "--holder", "h")
	p.both("claim", "1", "--holder", "other")
	p.both("claim", "1", "--holder", " ")
	p.both("claim", "1", "--holder", "h", "--seconds", "0")
	p.both("claim", "9", "--holder", "h")
	p.both("update", "1", "--title", "x")
	p.both("update", "1", "--holder", "h", "--generation", "1", "--status", "done")
	p.same("renew", "1", "--holder", "h", "--generation", "1", "--note", "renewed", "--json")
	p.same("release", "1", "--holder", "h", "--generation", "1")
	p.same("release", "1", "--holder", "h", "--generation", "1", "--json")
	p.same("claim", "3", "--holder", "h")
	p.both("complete", "3", "--holder", "h", "--generation", "1", "--note", "shipped")
	p.both("claim", "3", "--holder", "h")
	p.both("link", "2", "docs/a.md", "--kind", "doc")
	p.both("link", "2", "docs/a.md")
	p.both("event", "Migración <del> esquema", "--item", "2")
	p.both("event", "loose", "--repo", "/r", "--branch", "b", "--commit", "0123456789", "--actor", "me")
	p.both("blocked-by", "1", "2")
	p.both("blocked-by", "2", "3")
	p.both("blocked-by", "3", "1")
	p.both("blocked-by", "1", "9")
	p.both("blocked-by", "1", "9", "--home", "00000000-0000-4000-8000-000000000000")
	p.both("part-of", "1", "--parent", "2")
	p.both("part-of", "2", "--parent", "1")
	p.both("part-of", "1", "--clear")
	p.both("part-of", "3", "--parent", "2")
	p.both("dependencies", "1")
	p.both("home")
	p.both("record-commit", "--repo", "/gone", "--commit", "abcdef0123456789", "--subject", "s\nrest")
	p.both("record-commit", "--repo", "{}/nowhere", "--commit", "abcdef0999999999", "--branch", "")
	p.both("record-commit", "--repo", "/gone", "--commit", "abcdef0123456789")
	p.both("attach", "1", "abcdef0", "--repo", "/gone")
	p.both("attach", "1", "ABCDEF01234", "--repo", "/gone")
	p.both("attach", "1", "nothex!", "--repo", "/gone")
	p.both("attach", "1", "1111111", "--repo", "/gone")
	p.both("attach", "2", "abcdef0999999999")
	p.both("attribute", "2", "abcdef0123456789", "--actor", "claude", "--next", "after")
	p.both("claim", "2", "--holder", "h")
	p.both("attribute", "1", "abcdef0123456789", "--actor", "claude", "--repo", "/gone")
	p.both("list")
	p.both("list", "--all")
	p.both("history")
	p.both("history", "--item", "1")
	p.both("history", "--item", "99")
	p.both("history", "--unattached")
	p.both("history", "--search", "STRASSE")
	p.both("history", "--search", "MIGRACIÓN")
	p.both("history", "--search", "migracion")
	p.both("history", "--search", "2")
	p.both("history", "--search", "\xff")
	p.both("orient", "--offline", "--events", "3")
	p.both("orient", "--events", "0")
	if out, _ := p.same("orient"); !strings.Contains(out, "pull/1 is merged but") {
		t.Errorf("no pull request problem: %q", out)
	}
	p.same("fact", "set", "k/é", "a", "--source", "one")
	p.same("fact", "set", "k/é", "b", "--source", "two", "--observed", "--json")
	p.same("fact", "set", "other", "1", "--source", "one")
	p.both("fact", "set", " ", "a", "--source", "one")
	p.both("facts")
	p.both("facts", "--drift")
	p.both("facts", "other")
	p.both("facts", "none")
	p.both("orient", "--offline")
	p.both("fact", "unset", "other", "--source", "two")
	p.same("fact", "unset", "other", "--source", "one")
	p.same("migrate", "up")
	p.same("migrate", "down")
	p.same("migrate", "up")
}

func TestLedgerPathsAsReleased(t *testing.T) {
	p := newPair(t)
	for _, s := range []*side{p.released, p.ours} {
		must(t, os.MkdirAll(filepath.Join(s.dir, "Case"), 0o755))
		must(t, os.WriteFile(filepath.Join(s.dir, "plain"), []byte("zz"), 0o600))
		must(t, os.Symlink(filepath.Join(s.dir, "Case"), filepath.Join(s.dir, "link")))
	}
	p.same("orient", "--offline", "--json", "--directory", "{}/link/sub")
	p.same("export", "--json", "--out", "{}/out.json", "--directory", "{}/link")
	p.same("list", "--database", "{}/named.db")
	p.same("export", "--database", "{}/named.db", "--out", "{}/named.db")
	p.same("export", "--database", "{}/named.db", "--out", "{}/named.db-journal")
	p.same("export", "--database", "{}/named.db", "--out", "{}/nodir/x")
	p.same("export", "--database", "{}/named.db", "--out", "{}/Case")
	p.same("list", "--ledger", "{}/nowhere")
	p.same("list", "--database", "{}/plain")
	p.same("list", "--database", "{}/Case")
	p.same("list", "--directory", "{}/plain")
	p.same("list", "--ledger", "{}/named.db", "--json")
	p.same("migrate", "down", "--database", "{}/named.db")
	p.same("new", "x", "--next", "n", "--database", "{}/named.db")
	p.same("new", "x", "--next", "n")
	p.same("transfer", "1", "--to", "bad", "--out", "{}/packet")
	p.same("transfer", "1", "--to", "00000000-0000-4000-8000-000000000000", "--out", "{}/ledger/packet")
	p.same("transfer", "1", "--to", "00000000-0000-4000-8000-000000000000", "--out", "{}/ledger/ledger.db")
	p.same("transfer", "1", "--to", "00000000-0000-4000-8000-000000000000", "--out", "nodir/packet")
	p.same("accept", "{}/nowhere")
	p.same("accept", "{}/Case")
	p.same("capture-head", "--ledger", "{}/nowhere")
	p.same("setup-hooks", "--repo", p.repo, "--database", "{}/named.db")
	// The case of a path is the one the file system stores.
	p.same("orient", "--offline", "--json", "--directory", "{}/case")

	for _, name := range []string{"ledger/ledger.db", "named.db", "out.json"} {
		a, err := os.Stat(filepath.Join(p.released.dir, name))
		must(t, err)
		b, err := os.Stat(filepath.Join(p.ours.dir, name))
		must(t, err)
		if a.Mode() != b.Mode() {
			t.Errorf("%s: mode %v, released %v", name, b.Mode(), a.Mode())
		}
	}
}

// Links that loop or end at nothing, paths through a file and a database that
// may only be read.
func TestRefusedPathsAsReleased(t *testing.T) {
	p := newPair(t)
	for _, s := range []*side{p.released, p.ours} {
		must(t, os.WriteFile(s.dir+"/file", nil, 0o600))
		must(t, os.Symlink("nowhere", s.dir+"/dang"))
		must(t, os.Symlink("loop", s.dir+"/loop"))
		must(t, os.Symlink("made", s.dir+"/to-make"))
	}
	p.same("new", "x", "--next", "n", "--database", "{}/to-make")
	p.same("list", "--database", "{}/made")
	for _, line := range [][]string{
		{"list", "--ledger", "{}/file/x"},
		{"list", "--directory", "{}/file/x"},
		{"list", "--directory", "{}/dang"},
		{"list", "--directory", "{}/dang/x"},
		{"list", "--database", "{}/dang/x"},
		{"list", "--directory", "{}/loop"},
		{"list", "--database", "{}/loop"},
		{"list", "--ledger", "{}/loop"},
		{"repo", "add", "{}/loop"},
		{"sync", "--repo", "{}/loop"},
		{"export", "--out", "{}/loop"},
		{"transfer", "1", "--to", "00000000-0000-4000-8000-000000000000", "--out", "{}/loop/x"},
		{"record-commit", "--repo", "{}/loop", "--commit", "abcdef0123456789"},
	} {
		p.same(line...)
	}
	for _, s := range []*side{p.released, p.ours} {
		must(t, os.Chmod(s.dir+"/made", 0o400))
	}
	p.same("list", "--database", "{}/made")
	p.same("new", "y", "--next", "n", "--database", "{}/made")
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

func TestTransferAsReleased(t *testing.T) {
	p := newPair(t)
	homes := map[*side]string{}
	released, ours := p.same("home", "--json", "--database", "{}/other.db")
	homes[p.released], homes[p.ours] = strings.Trim(released, "\"\n"), strings.Trim(ours, "\"\n")
	p.same("new", "parent", "--next", "n")
	p.same("new", "moving é", "--next", "n", "--repo", "/r", "--pr", "https://example.invalid/1")
	p.same("new", "dep", "--next", "n")
	p.same("part-of", "2", "--parent", "1")
	p.same("blocked-by", "2", "3")
	p.same("record-commit", "--repo", "/r", "--commit", "abcdef0123456789", "--subject", "s")
	p.same("attach", "2", "abcdef0123456789")
	p.same("claim", "2", "--holder", "h")
	p.same("transfer", "2", "--to", "{v}", "--out", "{}/packet")
	p.sameWith(homes, "transfer", "2", "--to", "{v}", "--out", "{}/packet")
	p.sameWith(homes, "transfer", "2", "--to", "{v}", "--out", "{}/packet", "--holder", "h", "--generation", "1", "--json")
	p.sameWith(homes, "transfer", "2", "--to", "urn:uuid:{v}", "--out", "{}/again")
	for _, s := range []*side{p.released, p.ours} {
		if read(t, s.dir+"/packet") != read(t, s.dir+"/again") {
			t.Error("a second transfer wrote a different packet")
		}
	}
	if a, b := p.normal(p.released, read(t, p.released.dir+"/packet")), p.normal(p.ours, read(t, p.ours.dir+"/packet")); a != b {
		t.Errorf("packets differ:\n%s\n%s", a, b)
	}
	p.same("transfer", "2", "--to", "00000000-0000-4000-8000-000000000000", "--out", "{}/x")
	p.same("update", "2", "--title", "x")
	p.same("transfer", "1", "--to", "{v}", "--out", "{}/x") // not a UUID
	p.same("accept", "{}/packet")                           // wrong destination
	// The destination already knows the commit.
	p.same("record-commit", "--repo", "/r", "--commit", "abcdef0123456789", "--database", "{}/other.db")
	p.same("accept", "{}/packet", "--json", "--database", "{}/other.db")
	p.same("accept", "{}/packet", "--database", "{}/other.db")
	p.both("history", "--database", "{}/other.db")
	p.both("list", "--database", "{}/other.db")
	p.both("list", "--all")

	// Each program recognises the digest the other stored.
	for _, s := range []*side{p.released, p.ours} {
		got := p.across(s, s.dir+"/other.db", "accept", s.dir+"/packet", "--json")
		if got != "1\n" {
			t.Errorf("accepted again by the other program: %q", got)
		}
	}

	// Refusals of altered packets.
	original := map[*side]string{p.released: read(t, p.released.dir+"/packet"), p.ours: read(t, p.ours.dir+"/packet")}
	for _, change := range [][2]string{
		{`"version":1`, `"version":2`},
		{`"version":1`, `"version":"1"`},
		{`"version":1`, `"version":1.5`},
		{`"version":1`, `"version":true`},
		{`"version":1`, `"version":1,"version":1`},
		{`"version":1`, `"version":1,"extra":true`},
		{`"version":1`, `"version":1,"extra":"x"`},
		{`"generation":`, `"generation":-`},
		{`"generation":`, `"generation":"1","was":`},
		{`"title":`, `"name":`},
		{`"title":"`, `"title":"z`},
		{`"links":[`, `"links":{},"was":[`},
		{`"receipt":"`, `"receipt":"z`},
		{`{`, `[`},
		{`}`, ``},
	} {
		for s, packet := range original {
			altered := strings.Replace(packet, change[0], change[1], 1)
			must(t, os.WriteFile(s.dir+"/altered", []byte(altered), 0o600))
		}
		t.Log(change)
		p.same("accept", "{}/altered", "--database", "{}/other.db")
	}
}

func TestImportAsReleased(t *testing.T) {
	p := newPair(t)
	p.same("new", "one é \u2028", "--next", "n", "--repo", "/r")
	p.same("new", "two", "--next", "n")
	p.same("claim", "1", "--holder", "h")
	p.same("link", "1", "a")
	p.same("blocked-by", "1", "2")
	p.same("part-of", "1", "--parent", "2")
	p.same("record-commit", "--repo", "/r", "--commit", "abcdef0123456789")
	p.same("export", "--out", "{}/homeless.json")
	p.same("home")
	p.same("export", "--out", "{}/home.json")
	p.both("export")
	clean := func(s *side, name string) string { return p.normal(s, read(t, s.dir+"/"+name)) }
	if a, b := clean(p.released, "home.json"), clean(p.ours, "home.json"); a != b {
		t.Errorf("exports differ:\n%s\n%s", a, b)
	}
	p.same("import", "{}/home.json", "--database", "{}/a.db")
	p.same("restore", "{}/home.json", "--previous-home-offline", "--database", "{}/a.db", "--json")
	p.same("restore", "{}/home.json", "--previous-home-offline", "--database", "{}/a.db")
	p.same("restore", "{}/homeless.json", "--previous-home-offline", "--database", "{}/a.db")
	p.both("history", "--database", "{}/a.db")
	p.both("list", "--all", "--database", "{}/a.db")
	p.same("home", "--database", "{}/b.db")
	p.same("restore", "{}/home.json", "--previous-home-offline", "--database", "{}/b.db")
	p.same("import", "{}/homeless.json", "--database", "{}/c.db", "--json")
	p.same("restore", "{}/homeless.json", "--previous-home-offline", "--database", "{}/c.db")
	// Each program recognises the digest the other stored.
	for _, s := range []*side{p.released, p.ours} {
		for _, again := range [][2]string{{"home.json", "a.db"}, {"homeless.json", "c.db"}} {
			line := []string{"restore", s.dir + "/" + again[0], "--previous-home-offline"}
			if got := p.across(s, s.dir+"/"+again[1], line...); got != "" {
				t.Errorf("%v by the other program: %q", line, got)
			}
		}
	}
	original := map[*side]string{p.released: read(t, p.released.dir+"/homeless.json"), p.ours: read(t, p.ours.dir+"/homeless.json")}
	for _, change := range [][2]string{
		{`"schema_version":1`, `"schema_version":2`},
		{`"schema_version":1`, `"schema":1`},
		{`"schema_version":1`, `"schema_version":1,"home":1`},
		{`"work_items":`, `"items":`},
		{`"work_items":[`, `"work_items":1,"was":[`},
		{`"title":`, `"name":`},
		{`"title":`, `"extra":1,"title":`},
		{`"id":1`, `"id":0`},
		{`"id":1`, `"id":"1"`},
		{`"created":"2`, `"created":"x`},
		{`"created":"2`, `"created":"0`},
		{`"repos":"[`, `"repos":"{`},
		{`"repos":"[`, `"repos":"[1,`},
		{`"actor":"`, `"actor":null,"was":"`},
		{`"kind":"other"`, `"kind":true`},
	} {
		for s, text := range original {
			must(t, os.WriteFile(s.dir+"/altered", []byte(strings.Replace(text, change[0], change[1], 1)), 0o600))
		}
		t.Log(change)
		p.same("import", "{}/altered", "--database", "{}/d.db")
	}
}

func TestScanAsReleased(t *testing.T) {
	p := newPair(t)
	p.both("repo", "list")
	p.same("repo", "add", "{}")
	p.same("repo", "add", p.repo)
	p.same("repo", "add", p.repo, "--json")
	p.both("repo", "list")
	p.both("sync")
	// Each side records what the same Git history holds.
	commitFile(t, p.repo, "on main\twith a tab")
	tree := filepath.Join(p.root, "tree")
	git(t, p.repo, "worktree", "add", "-q", "-b", "a-branch", tree)
	side := commitFile(t, tree, "on a branch é")
	commitFile(t, p.repo, "diverges")
	t.Setenv("GIT_COMMITTER_EMAIL", githubCommitter)
	git(t, p.repo, "merge", "-q", "--no-ff", "-m", "merged by GitHub", "a-branch")
	commitFile(t, p.repo, "web edit")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	p.same("sync")
	p.both("history")
	p.both("sync")
	commitFile(t, tree, "more")
	p.same("sync", "--json", "--repo", tree)
	p.both("history")
	p.same("sync", "--repo", "{}")
	// A head the last scan saw goes away.
	git(t, tree, "reset", "-q", "--hard", "HEAD~1")
	commitFile(t, tree, "rewritten")
	git(t, p.repo, "reflog", "expire", "--expire=now", "--all")
	git(t, p.repo, "gc", "-q", "--prune=now")
	p.both("orient", "--offline")
	p.both("orient", "--offline", "--no-scan")
	p.same("new", "x", "--next", "n")
	p.same("new", "y", "--next", "n")
	p.both("attach", "1", side, "--repo", tree)
	p.both("attribute", "1", "--actor", "a", "--repo", p.repo)
	p.both("attribute", "2", side[:9], "--actor", "b", "--repo", p.repo)
	p.both("attach", "1", "HEAD", "--repo", "{}")
	p.both("attribute", "1", "--actor", "a")
	git(t, p.repo, "worktree", "remove", "--force", tree)
	p.both("attribute", "2", side, "--actor", "c", "--repo", tree)
	p.both("attribute", "2", "--actor", "c", "--repo", tree)

	// Receipts: hooks, capture and the drain.
	p.same("setup-hooks", "--repo", p.repo, "--dry-run")
	p.same("capture-head", "--directory", "{}/ledger")
	for _, s := range []struct{ dir string }{{p.released.dir}, {p.ours.dir}} {
		must(t, os.MkdirAll(s.dir+"/ledger/pending", 0o700))
	}
	old := p.work
	p.work = p.repo
	commitFile(t, p.repo, "captured \"quoted\"")
	p.same("capture-head", "--directory", "{}/ledger")
	p.work = old
	receipts := func(dir string) string {
		entries, err := os.ReadDir(dir + "/ledger/pending")
		must(t, err)
		if len(entries) != 1 || !regexp.MustCompile(`^\d{20}-[0-9a-f]{32}\.json$`).MatchString(entries[0].Name()) {
			t.Fatalf("receipts: %v", entries)
		}
		return stamps.ReplaceAllString(read(t, dir+"/ledger/pending/"+entries[0].Name()), "TIME")
	}
	if a, b := receipts(p.released.dir), receipts(p.ours.dir); a != b {
		t.Errorf("receipts differ:\n%s\n%s", a, b)
	}
	p.both("history", "--unattached")
	for _, bad := range []string{"{}", "[]", "{", `{"repo":1}`} {
		for _, s := range []string{p.released.dir, p.ours.dir} {
			must(t, os.WriteFile(s+"/ledger/pending/bad.json", []byte(bad), 0o600))
		}
		p.same("list")
	}
	for _, s := range []string{p.released.dir, p.ours.dir} {
		must(t, os.Remove(s+"/ledger/pending/bad.json"))
	}

	must(t, os.Rename(p.repo, p.repo+".gone"))
	p.both("sync")
	p.both("orient", "--offline")
	p.both("repo", "remove", p.repo)
	p.both("repo", "remove", p.repo)
}

// Several clones are read at once, more than a scan runs together, and one
// that cannot be read does not stop the rest.
func TestScanManyAsReleased(t *testing.T) {
	p := newPair(t)
	var repos []string
	for i := range maxParallel + 3 {
		repo := filepath.Join(p.root, "many", strconv.Itoa(i))
		must(t, os.MkdirAll(repo, 0o755))
		git(t, repo, "init", "-q", "-b", "main")
		commitFile(t, repo, "first")
		p.same("repo", "add", repo)
		repos = append(repos, repo)
	}
	for _, repo := range repos {
		commitFile(t, repo, "in "+filepath.Base(repo))
	}
	must(t, os.RemoveAll(repos[3]))
	p.both("sync")
	p.both("history")
}

func TestHooksAsReleased(t *testing.T) {
	p := newPair(t)
	// Each side installs into its own clone.
	for _, s := range []*side{p.released, p.ours} {
		git(t, s.dir, "init", "-q", "repo")
	}
	p.same("setup-hooks", "--repo", "{}/repo", "--dry-run")
	p.same("setup-hooks", "--repo", "{}/repo")
	p.same("setup-hooks", "--repo", "{}/repo")
	p.same("setup-hooks", "--repo", "{}/repo", "--directory", "{}/second")
	a, b := read(t, p.released.dir+"/repo/.git/hooks/post-commit"), read(t, p.ours.dir+"/repo/.git/hooks/post-commit")
	if p.normal(p.released, a) != p.normal(p.ours, b) {
		t.Errorf("hooks differ:\n%s\n%s", a, b)
	}
	for _, s := range []*side{p.released, p.ours} {
		git(t, s.dir+"/repo", "config", "core.hooksPath", "x")
	}
	p.same("setup-hooks", "--repo", "{}/repo")
	p.same("setup-hooks", "--repo", p.work) // not a repository
	p.same("capture-head")
}
