package store

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func work(t *testing.T, l *Ledger, args WorkArgs) *Work {
	t.Helper()
	w, err := l.Work(args)
	must(t, err)
	return w
}

// newItem adds an item the way the new command does.
func newItem(t *testing.T, l *Ledger, title string, repos ...string) string {
	t.Helper()
	args := NewWorkArgs()
	args.Title, args.Next = &title, ptr("next")
	w := work(t, l, args)
	id, err := w.CreateItem()
	must(t, err)
	r, err := l.MergedRefs(id, "repos", repos)
	must(t, err)
	p, err := l.MergedRefs(id, "prs", []string{"https://github.com/o/r/pull/1"})
	must(t, err)
	must(t, w.UpdateItem(id, r, p))
	must(t, w.LinkPR(id, "https://github.com/o/r/pull/1"))
	return id
}

func TestMergedRefs(t *testing.T) {
	l := open(t, create(t))
	id := newItem(t, l, "a", "/é<>", "/é<>", "/b")
	got := value(t, l, "SELECT repos FROM work_items WHERE id=?", id)
	if want := `["/\u00e9<>", "/b"]`; got != want {
		t.Errorf("repos = %s, want %s", got, want)
	}
}

func TestWorkCommands(t *testing.T) {
	l := open(t, create(t))
	one, two := newItem(t, l, "one\n\"<é>"), newItem(t, l, "two")
	if got := value(t, l, "SELECT title FROM work_items WHERE id=?", one); got != "one\n\"<é>" {
		t.Errorf("title = %q", got)
	}

	args := NewWorkArgs()
	args.Item, args.Holder = ptr(int64(1)), ptr("h")
	w := work(t, l, args)
	held, err := w.HeldOrDone()
	must(t, err)
	if held {
		t.Fatal("held before a claim")
	}
	if err := w.Guard(); !errors.Is(err, ErrClaimMismatch) {
		t.Fatalf("Guard = %v", err)
	}
	claim, err := w.Lease("claim")
	must(t, err)
	if !strings.HasPrefix(claim, `{"item":1,"generation":1,"holder":"h","expires":"`) {
		t.Errorf("claim = %s", claim)
	}
	args.Generation = ptr(int64(1))
	w = work(t, l, args)
	must(t, w.Guard())
	args.Note = ptr("done it")
	claim, err = work(t, l, args).Lease("complete")
	must(t, err)
	if claim != `{"item":1,"generation":1,"holder":null,"expires":null}` {
		t.Errorf("completed claim = %s", claim)
	}
	if got := value(t, l, "SELECT status||' '||next_step FROM work_items WHERE id=1"); got != "done done it" {
		t.Errorf("item = %q", got)
	}
	if got := value(t, l, "SELECT summary FROM events ORDER BY id DESC"); got != "complete generation 1: done it" {
		t.Errorf("summary = %q", got)
	}

	args = NewWorkArgs()
	args.Item, args.TargetID = ptr(int64(2)), ptr(int64(1))
	w = work(t, l, args)
	exists, err := w.TargetExists()
	must(t, err)
	cycle, err := w.Cycles(BlockedBy)
	must(t, err)
	if !exists || cycle {
		t.Fatalf("exists %v cycle %v", exists, cycle)
	}
	must(t, w.AddDependency())
	must(t, w.SetParent())
	deps, err := w.Dependencies()
	must(t, err)
	if deps != `[{"home":"","target":1}]` {
		t.Errorf("dependencies = %s", deps)
	}
	args.Item, args.TargetID = ptr(int64(1)), ptr(int64(2))
	for _, relation := range []Relation{PartOf, BlockedBy} {
		cycle, err = work(t, l, args).Cycles(relation)
		must(t, err)
		if !cycle {
			t.Errorf("no cycle in %s", relation)
		}
	}
	args.Item = ptr(int64(2))
	must(t, work(t, l, args).ClearParent())

	args = NewWorkArgs()
	args.Item, args.Target, args.Summary = ptr(int64(2)), ptr("docs/x"), ptr("said")
	w = work(t, l, args)
	must(t, w.AddLink())
	event, err := w.AddEvent()
	must(t, err)
	if got := value(t, l, "SELECT actor||repo IS NULL FROM events WHERE id=?", event); got != "1" {
		t.Errorf("event repo is not NULL")
	}

	hash := strings.Repeat("ab", 20)
	args = NewWorkArgs()
	args.Repo, args.Commit, args.Subject = ptr("/tree"), &hash, "subject"
	must(t, l.SetClone("/tree", "/clone"))
	must(t, work(t, l, args).RecordCommit())
	must(t, work(t, l, args).RecordCommit())
	latest, err := l.LatestUnclaimed("", "/clone")
	must(t, err)
	found, err := l.FindCommit("/tree", "", hash[:7], "")
	must(t, err)
	if latest == "" || latest != found {
		t.Fatalf("latest %q found %q", latest, found)
	}
	repo, err := l.CommitRepo(found)
	must(t, err)
	if repo != "/clone" {
		t.Errorf("repo = %q", repo)
	}
	args = NewWorkArgs()
	args.Item, args.Actor = ptr(int64(2)), "claude"
	w = work(t, l, args)
	previous, err := w.PreviousItem(found)
	must(t, err)
	got, err := w.AttachEvent(found, "attribute")
	must(t, err)
	if previous != "" || got != `"`+hash+`"` {
		t.Errorf("previous %q hash %s", previous, got)
	}
	unavailable, err := w.Unavailable(two)
	must(t, err)
	if unavailable {
		t.Error("item two is free")
	}
}

func TestTransferAndSnapshot(t *testing.T) {
	l := open(t, create(t))
	id := newItem(t, l, "one")
	home, err := l.Identity()
	must(t, err)
	again, err := l.Identity()
	must(t, err)
	if len(home) != 36 || home != again {
		t.Fatalf("home %q then %q", home, again)
	}
	other, err := l.NewUUID()
	must(t, err)
	packet, err := l.BuildPacket(other, home, other, id)
	must(t, err)
	if !json.Valid([]byte(packet)) {
		t.Fatalf("packet = %s", packet)
	}
	must(t, l.DropClaim(id))
	must(t, l.AddItemEvent("t", "human", "left", id))
	must(t, l.SaveDeparture(id, other, packet))
	destination, err := l.Departure(id)
	must(t, err)
	stored, err := l.DeparturePacket(id)
	must(t, err)
	if destination != other || stored != packet {
		t.Error("departure not stored")
	}

	item, err := l.ImportItem(ImportedItem{Title: "in", Status: "active", Repos: "[]", PRs: "[]", NextStep: "n", Created: "c", Updated: "u"})
	must(t, err)
	must(t, l.ImportLink(item, "doc", "d", "a"))
	commit := ImportedEvent{Time: "t", Actor: "a", Summary: "s", Repo: ptr("/r"), CommitHash: ptr("abc")}
	must(t, l.ImportEvent(item, commit))
	must(t, l.ImportEvent(item, commit))
	if got := value(t, l, "SELECT summary||'|'||coalesce(commit_hash,'-') FROM events ORDER BY id DESC"); got != "s [source commit abc]|-" {
		t.Errorf("second import = %q", got)
	}
	must(t, l.ImportDependency(item, "h", 3))
	must(t, l.AddArrival("receipt", item, "digest", 4))
	must(t, l.AddAcceptEvent("t", "arrived", item))
	arrived, digest, err := l.Arrival("receipt")
	must(t, err)
	if arrived != item || digest != "digest" {
		t.Errorf("arrival %s %s", arrived, digest)
	}

	export, err := l.Export()
	must(t, err)
	var document map[string]json.RawMessage
	must(t, json.Unmarshal([]byte(export), &document))
	empty := open(t, create(t))
	occupied, err := empty.Occupied()
	must(t, err)
	if occupied {
		t.Fatal("new ledger is occupied")
	}
	for _, table := range []string{"work_items", "events", "links", "claims", "edges", "parents", "departures", "arrivals"} {
		must(t, empty.InsertRows(table, document[table]))
	}
	must(t, empty.SetImportDigest("d"))
	must(t, empty.SetHome(home))
	loaded, err := empty.Export()
	must(t, err)
	strip := func(s string) string { return s[strings.Index(s, `"work_items"`):] }
	if strip(loaded) != strip(export) {
		t.Errorf("loaded export differs:\n%s\n%s", loaded, export)
	}
	stamp, err := l.CanonicalTimestamp("2020-02-30T00:00:00Z")
	must(t, err)
	if stamp != "2020-03-01T00:00:00Z" {
		t.Errorf("stamp = %q", stamp)
	}
}

func TestObserveAndCapture(t *testing.T) {
	l := open(t, create(t))
	must(t, l.AddRepository("/c"))
	unscanned, err := l.Unscanned("/c")
	must(t, err)
	if !unscanned {
		t.Fatal("new repository is scanned")
	}
	must(t, l.ReplaceHeads("/c", []Head{{"main", "abc"}}))
	must(t, l.MarkScanned("/c"))
	heads, err := l.Heads("/c")
	must(t, err)
	if heads != `[["main","abc"]]` {
		t.Errorf("heads = %s", heads)
	}
	commits := []ScannedCommit{{Hash: "h1", Time: 0, Subject: "s", Branch: "main", Repo: "/c"}}
	for _, want := range []int64{1, 0} {
		added, err := l.RecordScanned("/c", commits)
		must(t, err)
		if added != want {
			t.Errorf("added = %d, want %d", added, want)
		}
	}
	if got := value(t, l, "SELECT time FROM events"); got != "1970-01-01T00:00:00Z" {
		t.Errorf("time = %s", got)
	}
	for _, document := range []func() (string, error){l.Repositories, l.Tracked,
		func() (string, error) { return l.List(true) },
		func() (string, error) { return l.History(nil, true) },
		func() (string, error) { return l.Orient("db", 0) }} {
		got, err := document()
		must(t, err)
		if !json.Valid([]byte(got)) {
			t.Errorf("document = %q", got)
		}
	}
	if _, err := l.History(ptr(int64(9)), false); !errors.Is(err, ErrUnknownWorkItem) {
		t.Errorf("History = %v", err)
	}

	removed, err := l.RemoveRepository("/c")
	must(t, err)
	gone, err := l.RemoveRepository("/c")
	must(t, err)
	if !removed || gone {
		t.Errorf("removed %v then %v", removed, gone)
	}

	receipt := []byte(`{"repo":"/w","clone":"/c","commit_hash":"h2","branch":null,"summary":"x","time":"2020-01-01T00:00:00Z"}`)
	must(t, l.IngestReceipt(receipt))
	must(t, l.IngestReceipt(receipt))
	must(t, l.RecordCaptured())
	must(t, l.RecordCaptured())
	clone, err := l.CloneOf("/w")
	must(t, err)
	if clone != "/c" || value(t, l, "SELECT count(*) FROM events") != "2" {
		t.Errorf("clone %q", clone)
	}

	must(t, l.SetFact("k", "a", "1", true))
	must(t, l.SetFact("k", "b", "2", false))
	drift, err := l.Facts("k", true)
	must(t, err)
	if !strings.Contains(drift, `"drift":true`) {
		t.Errorf("drift = %s", drift)
	}
	had, err := l.UnsetFact("k", "a")
	must(t, err)
	missing, err := l.UnsetFact("k", "a")
	must(t, err)
	if !had || missing {
		t.Errorf("unset %v then %v", had, missing)
	}

	must(t, l.Commit())
	must(t, l.Begin(false))
	must(t, l.Commit())
	must(t, l.Begin(true))
}
