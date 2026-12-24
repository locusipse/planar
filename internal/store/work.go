package store

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/locusipse/planar/internal/jsontext"
)

// uuidSQL draws a lowercase version 4 UUID.
const uuidSQL = "lower(hex(randomblob(4))||'-'||hex(randomblob(2))||'-4'||substr(hex(randomblob(2)),2)||'-'||substr('89ab',1+(random() & 3),1)||substr(hex(randomblob(2)),2)||'-'||hex(randomblob(6)))"

// WorkArgs are the arguments of one work command, which its statements read
// as JSON. A nil pointer is SQL NULL. Start from NewWorkArgs.
type WorkArgs struct {
	To, Out                     *string
	TargetID                    *int64
	ExternalHome                string
	Clear                       bool
	Subject                     string
	Item                        *int64
	Title, Next, Status, Holder *string
	Generation                  *int64
	Seconds                     int64
	Note                        *string
	Repos, PRs                  []string
	Target                      *string
	Kind                        string
	Summary                     *string
	Actor                       string
	Repo, Branch, Commit        *string
}

// NewWorkArgs holds the defaults a command starts from.
func NewWorkArgs() WorkArgs { return WorkArgs{Seconds: 900, Kind: "other", Actor: "human"} }

func (a WorkArgs) payload() string {
	b := []byte{'{'}
	key := func(name string) {
		if len(b) > 1 {
			b = append(b, ',')
		}
		b = append(jsontext.AppendString(b, name, false), ':')
	}
	text := func(name, value string) {
		key(name)
		b = jsontext.AppendString(b, value, false)
	}
	optional := func(name string, value *string) {
		if value == nil {
			key(name)
			b = append(b, "null"...)
			return
		}
		text(name, *value)
	}
	number := func(name string, value *int64) {
		key(name)
		if value == nil {
			b = append(b, "null"...)
			return
		}
		b = strconv.AppendInt(b, *value, 10)
	}
	list := func(name string, values []string) {
		key(name)
		b = append(b, '[')
		for i, v := range values {
			if i > 0 {
				b = append(b, ',')
			}
			b = jsontext.AppendString(b, v, false)
		}
		b = append(b, ']')
	}
	optional("to", a.To)
	optional("out", a.Out)
	number("target_id", a.TargetID)
	text("external_home", a.ExternalHome)
	key("clear")
	b = strconv.AppendBool(b, a.Clear)
	text("subject", a.Subject)
	number("item", a.Item)
	optional("title", a.Title)
	optional("next", a.Next)
	optional("status", a.Status)
	optional("holder", a.Holder)
	number("generation", a.Generation)
	number("seconds", &a.Seconds)
	optional("note", a.Note)
	list("repos", a.Repos)
	list("prs", a.PRs)
	optional("target", a.Target)
	text("kind", a.Kind)
	optional("summary", a.Summary)
	text("actor", a.Actor)
	optional("repo", a.Repo)
	optional("branch", a.Branch)
	optional("commit", a.Commit)
	return string(append(b, '}'))
}

// Now is the current UTC time as the ledger stores it.
func (l *Ledger) Now() (string, error) { return l.scalar("SELECT strftime('%FT%TZ','now')") }

// Identity is the ledger's home UUID, drawn and stored on first use.
func (l *Ledger) Identity() (string, error) {
	if err := l.exec("INSERT OR IGNORE INTO settings(key,value) VALUES('home'," + uuidSQL + ")"); err != nil {
		return "", err
	}
	return l.scalar("SELECT value FROM settings WHERE key='home'")
}

// NewUUID draws a random UUID.
func (l *Ledger) NewUUID() (string, error) { return l.scalar("SELECT " + uuidSQL) }

// Work is one work command on an open ledger: its arguments and its time.
type Work struct {
	l       *Ledger
	payload string
	// At is the time the command records.
	At string
}

// Work binds the arguments of a command and takes its time.
func (l *Ledger) Work(args WorkArgs) (*Work, error) {
	at, err := l.Now()
	if err != nil {
		return nil, err
	}
	return &Work{l: l, payload: args.payload(), At: at}, nil
}

func (w *Work) query(sql string) (string, error) { return w.l.scalar(sql, w.payload) }
func (w *Work) timed(sql string) (string, error) { return w.l.scalar(sql, w.payload, w.At) }

// ItemExists reports whether the command's item is in the ledger.
func (w *Work) ItemExists() (bool, error) {
	return w.l.found("SELECT id FROM work_items WHERE id=?1->>'item'", w.payload)
}

// Departed reports whether authority over the item has been transferred.
func (w *Work) Departed() (bool, error) {
	return w.l.found("SELECT 1 FROM departures WHERE item=?1->>'item'", w.payload)
}

// Guard returns ErrClaimMismatch unless the holder and generation are those of
// the item's live claim, or neither is given and there is none.
func (w *Work) Guard() error {
	ok, err := w.timed("WITH live AS (SELECT holder,generation FROM claims WHERE item=?1->>'item' AND holder IS NOT NULL AND expires>?2) " +
		"SELECT CASE WHEN EXISTS(SELECT 1 FROM live) THEN EXISTS(SELECT 1 FROM live WHERE holder=?1->>'holder' AND generation=?1->>'generation') ELSE (?1->>'holder' IS NULL AND ?1->>'generation' IS NULL) END")
	if err != nil {
		return err
	}
	if ok != "1" {
		return ErrClaimMismatch
	}
	return nil
}

// HeldOrDone reports whether the item is done or has a live claim.
func (w *Work) HeldOrDone() (bool, error) {
	value, err := w.timed("SELECT 1 WHERE EXISTS(SELECT 1 FROM work_items WHERE id=?1->>'item' AND status='done') OR EXISTS(SELECT 1 FROM claims WHERE item=?1->>'item' AND holder IS NOT NULL AND expires>?2)")
	return value != "", err
}

// Lease applies step, one of claim, renew, release and complete, to the item's
// claim, records it as an event and returns the claim as JSON.
func (w *Work) Lease(step string) (string, error) {
	claim, err := w.l.scalar("INSERT INTO claims(item,generation,holder,expires) VALUES(?1->>'item',1,?1->>'holder',strftime('%FT%TZ',?2,printf('+%d seconds',?1->>'seconds'))) "+
		"ON CONFLICT(item) DO UPDATE SET generation=claims.generation+(?3='claim'), holder=CASE WHEN ?3 IN ('claim','renew') THEN excluded.holder END, expires=CASE WHEN ?3 IN ('claim','renew') THEN excluded.expires END "+
		"RETURNING json_object('item',item,'generation',generation,'holder',holder,'expires',expires)", w.payload, w.At, step)
	if err != nil {
		return "", err
	}
	if err := w.l.run("UPDATE work_items SET updated=?2,next_step=coalesce(nullif(?1->>'note',''),next_step),status=CASE WHEN ?3='complete' THEN 'done' ELSE status END WHERE id=?1->>'item'", w.payload, w.At, step); err != nil {
		return "", err
	}
	err = w.l.run("INSERT INTO events(time,actor,summary,work_item_id) SELECT ?2,?1->>'holder',printf('%s generation %d',?3,generation)||coalesce(': '||nullif(?1->>'note',''),''),item FROM claims WHERE item=?1->>'item'", w.payload, w.At, step)
	return claim, err
}

// Dependencies is the JSON list of what the item waits on, directly or through
// items of this home.
func (w *Work) Dependencies() (string, error) {
	return w.query("WITH RECURSIVE deps(home,target) AS (SELECT home,target FROM edges WHERE item=?1->>'item' UNION SELECT e.home,e.target FROM edges e JOIN deps d ON d.home='' AND d.target=e.item) " +
		"SELECT json_group_array(json_object('home',home,'target',target) ORDER BY home,target) FROM deps")
}

// Relation is a kind of link between work items.
type Relation string

// The two relations.
const (
	PartOf    Relation = "parents"
	BlockedBy Relation = "edges"
)

// TargetExists reports whether the command's target item is in this ledger.
func (w *Work) TargetExists() (bool, error) {
	return w.l.found("SELECT id FROM work_items WHERE id=?1->>'target_id'", w.payload)
}

// Cycles reports whether the target already reaches the item.
func (w *Work) Cycles(relation Relation) (bool, error) {
	if relation != PartOf && relation != BlockedBy {
		return false, fmt.Errorf("unknown relation %q", relation)
	}
	value, err := w.query("WITH RECURSIVE ancestors(id) AS (SELECT ?1->>'target_id' UNION SELECT e.target FROM " + string(relation) +
		" e JOIN ancestors a ON e.item=a.id WHERE e.home='') SELECT 1 FROM ancestors WHERE id=?1->>'item'")
	return value != "", err
}

// ClearParent removes the item's parent.
func (w *Work) ClearParent() error {
	_, err := w.query("DELETE FROM parents WHERE item=?1->>'item'")
	return err
}

// SetParent makes the item part of the target.
func (w *Work) SetParent() error {
	_, err := w.query("INSERT INTO parents VALUES(?1->>'item',?1->>'external_home',?1->>'target_id') ON CONFLICT(item) DO UPDATE SET target=excluded.target,home=excluded.home")
	return err
}

// AddDependency makes the item wait on the target.
func (w *Work) AddDependency() error {
	_, err := w.query("INSERT INTO edges VALUES(?1->>'item',?1->>'external_home',?1->>'target_id') ON CONFLICT(item,home,target) DO NOTHING")
	return err
}

// AddLink records the command's link and marks the item updated.
func (w *Work) AddLink() error {
	if _, err := w.timed("INSERT INTO links(work_item_id,kind,target,added) VALUES(?1->>'item',?1->>'kind',?1->>'target',?2) ON CONFLICT(work_item_id,target) DO NOTHING"); err != nil {
		return err
	}
	_, err := w.timed("UPDATE work_items SET updated=?2 WHERE id=?1->>'item'")
	return err
}

// AddEvent records the command's event and returns its ID.
func (w *Work) AddEvent() (string, error) {
	return w.timed("INSERT INTO events(time,repo,branch,commit_hash,actor,summary,work_item_id) VALUES(?2,?1->>'repo',?1->>'branch',?1->>'commit',?1->>'actor',?1->>'summary',?1->>'item') RETURNING id")
}

// RecordCommit adds the command's commit as an unclaimed event unless its
// clone already has it.
func (w *Work) RecordCommit() error {
	_, err := w.timed("INSERT INTO events(time,repo,branch,commit_hash,actor,summary) SELECT ?2,?1->>'repo',NULLIF(?1->>'branch',''),?1->>'commit','unclaimed',?1->>'subject' " +
		"WHERE NOT EXISTS (SELECT 1 FROM events e WHERE e.commit_hash=?1->>'commit' AND coalesce((SELECT clone FROM clones WHERE path=e.repo),e.repo)=coalesce((SELECT clone FROM clones WHERE path=?1->>'repo'),?1->>'repo')) " +
		"ON CONFLICT(repo,commit_hash) DO NOTHING")
	return err
}

// CreateItem adds a work item and returns its ID. UpdateItem fills its lists.
func (w *Work) CreateItem() (string, error) {
	return w.timed("INSERT INTO work_items(title,status,next_step,repos,prs,created,updated) VALUES(?1->>'title',coalesce(?1->>'status','active'),?1->>'next','[]','[]',?2,?2) RETURNING id")
}

// MergedRefs is the item's repos or prs list with add appended, without
// repeats, encoded as the ledger stores it.
func (l *Ledger) MergedRefs(id, column string, add []string) (string, error) {
	if column != "repos" && column != "prs" {
		return "", fmt.Errorf("unknown list %q", column)
	}
	old, err := l.scalar("SELECT "+column+" FROM work_items WHERE id=?1", id)
	if err != nil {
		return "", err
	}
	var values []string
	if err := json.Unmarshal([]byte(old), &values); err != nil {
		return "", ErrSyntax
	}
	seen := map[string]bool{}
	var encoded []string
	for _, v := range append(values, add...) {
		if !seen[v] {
			seen[v] = true
			encoded = append(encoded, string(jsontext.AppendString(nil, v, true)))
		}
	}
	return "[" + strings.Join(encoded, ", ") + "]", nil
}

// UpdateItem applies the command's title, status and next step to item id and
// stores its lists, as MergedRefs encodes them.
func (w *Work) UpdateItem(id, repos, prs string) error {
	return w.l.run("UPDATE work_items SET title=coalesce(?1->>'title',title),status=coalesce(?1->>'status',status),next_step=coalesce(?1->>'next',next_step),updated=?2,repos=?4,prs=?5 WHERE id=?3", w.payload, w.At, id, repos, prs)
}

// LinkPR links a pull request to item id.
func (w *Work) LinkPR(id, url string) error {
	return w.l.run("INSERT INTO links(work_item_id,kind,target,added) VALUES(?1,'pr',?2,?3) ON CONFLICT(work_item_id,target) DO NOTHING", id, url, w.At)
}

// near matches events recorded in the checkout ?1, the clone ?2 or one of its
// worktrees.
const near = "(repo=?1 OR repo=?2 OR repo IN (SELECT path FROM clones WHERE clone=?2 AND ?2!=''))"

// LatestUnclaimed is the ID of the latest unclaimed commit event of the
// checkout top, its clone or a worktree of it, or "".
func (l *Ledger) LatestUnclaimed(top, clone string) (string, error) {
	return l.scalar("SELECT id FROM events WHERE "+near+" AND actor='unclaimed' AND commit_hash IS NOT NULL ORDER BY time DESC,id DESC LIMIT 1", top, clone)
}

// FindCommit is the ID of the event of the commit that starts with prefix,
// which must equal sha when sha is known; "" when there is none. Of several,
// the one recorded in the checkout, then near it, is taken; otherwise it is
// ErrAmbiguousCommit.
func (l *Ledger) FindCommit(top, clone, prefix, sha string) (string, error) {
	found, err := l.scalar("WITH c AS (SELECT id,repo=?1 AS exact,"+near+" AS near FROM events WHERE substr(commit_hash,1,length(?3))=?3 AND (?4='' OR commit_hash=?4)) "+
		"SELECT CASE WHEN (SELECT count(*) FROM c)=1 THEN (SELECT id FROM c) WHEN (SELECT count(*) FROM c WHERE exact)=1 THEN (SELECT id FROM c WHERE exact) "+
		"WHEN (SELECT count(*) FROM c WHERE near)=1 THEN (SELECT id FROM c WHERE near) WHEN (SELECT count(*) FROM c)=0 THEN '' ELSE 'ambiguous' END", top, clone, prefix, sha)
	if err == nil && found == "ambiguous" {
		return "", ErrAmbiguousCommit
	}
	return found, err
}

// PreviousItem is the other item that event eventID is attached to, or "".
func (w *Work) PreviousItem(eventID string) (string, error) {
	return w.l.scalar("SELECT work_item_id FROM events WHERE id=?2 AND work_item_id!=?1->>'item'", w.payload, eventID)
}

// Unavailable reports whether item has been transferred or has a live claim.
func (w *Work) Unavailable(item string) (bool, error) {
	return w.l.found("SELECT 1 WHERE EXISTS(SELECT 1 FROM departures WHERE item=?1) OR EXISTS(SELECT 1 FROM claims WHERE item=?1 AND holder IS NOT NULL AND expires>?2)", item, w.At)
}

// CommitRepo is the clone of the event's repository, or the repository itself.
func (l *Ledger) CommitRepo(eventID string) (string, error) {
	return l.scalar("SELECT coalesce((SELECT clone FROM clones WHERE path=e.repo),e.repo) FROM events e WHERE id=?1", eventID)
}

// AttachEvent attaches event eventID to the item; for step "attribute" the
// command's actor replaces the event's. It returns the commit hash as JSON.
func (w *Work) AttachEvent(eventID, step string) (string, error) {
	return w.l.scalar("UPDATE events SET work_item_id=?1->>'item',actor=CASE WHEN ?3='attribute' THEN coalesce(nullif(?1->>'actor',''),actor) ELSE actor END WHERE id=?2 RETURNING json_quote(commit_hash)", w.payload, eventID, step)
}
