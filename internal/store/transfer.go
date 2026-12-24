package store

import (
	_ "embed"
	"strconv"

	"github.com/locusipse/planar/internal/jsontext"
)

//go:embed sql/packet.sql
var packetSQL string

// Departure is the home that item's authority went to, or "".
func (l *Ledger) Departure(item string) (string, error) {
	return l.scalar("SELECT destination FROM departures WHERE item=?", item)
}

// DeparturePacket is the packet item left with.
func (l *Ledger) DeparturePacket(item string) (string, error) {
	return l.scalar("SELECT packet FROM departures WHERE item=?", item)
}

// DropClaim ends item's claim, keeping its generation.
func (l *Ledger) DropClaim(item string) error {
	return l.run("UPDATE claims SET holder=NULL,expires=NULL WHERE item=?", item)
}

// AddItemEvent records an event of item that names no commit.
func (l *Ledger) AddItemEvent(at, actor, summary, item string) error {
	return l.run("INSERT INTO events(time,actor,summary,work_item_id) VALUES(?,?,?,?)", at, actor, summary, item)
}

// BuildPacket is the transfer packet of item as JSON.
func (l *Ledger) BuildPacket(receipt, source, destination, item string) (string, error) {
	return l.scalar(packetSQL, receipt, source, destination, item)
}

// SaveDeparture records that item left for destination with packet.
func (l *Ledger) SaveDeparture(item, destination, packet string) error {
	return l.run("INSERT INTO departures(item,destination,packet) VALUES(?,?,?)", item, destination, packet)
}

// Arrival is the item and packet digest accepted under receipt, or "", "".
func (l *Ledger) Arrival(receipt string) (item, digest string, err error) {
	if digest, err = l.scalar("SELECT digest FROM arrivals WHERE receipt=?", receipt); err != nil || digest == "" {
		return "", digest, err
	}
	item, err = l.scalar("SELECT item FROM arrivals WHERE receipt=?", receipt)
	return item, digest, err
}

// ImportedItem is a work item as a packet carries it.
type ImportedItem struct {
	Title, Status, Repos, PRs, NextStep, Created, Updated string
}

// ImportItem adds a packet's work item and returns its new ID.
func (l *Ledger) ImportItem(w ImportedItem) (string, error) {
	return l.scalar("INSERT INTO work_items(title,status,repos,prs,next_step,created,updated) VALUES(?,?,?,?,?,?,?) RETURNING id",
		w.Title, w.Status, w.Repos, w.PRs, w.NextStep, w.Created, w.Updated)
}

// ImportLink adds a packet's link to item.
func (l *Ledger) ImportLink(item, kind, target, added string) error {
	return l.run("INSERT INTO links(work_item_id,kind,target,added) VALUES(?,?,?,?)", item, kind, target, added)
}

// ImportedEvent is an event as a packet carries it.
type ImportedEvent struct {
	Time, Actor, Summary     string
	Repo, Branch, CommitHash *string
}

// ImportEvent adds a packet's event to item. A commit this ledger already
// holds keeps its local attribution; the imported event only names it.
func (l *Ledger) ImportEvent(item string, event ImportedEvent) error {
	row := jsontext.AppendString([]byte(`{"time":`), event.Time, false)
	row = jsontext.AppendString(append(row, `,"actor":`...), event.Actor, false)
	row = jsontext.AppendString(append(row, `,"summary":`...), event.Summary, false)
	for _, field := range []struct {
		name  string
		value *string
	}{{"repo", event.Repo}, {"branch", event.Branch}, {"commit_hash", event.CommitHash}} {
		row = append(append(append(row, `,"`...), field.name...), `":`...)
		if field.value == nil {
			row = append(row, "null"...)
		} else {
			row = jsontext.AppendString(row, *field.value, false)
		}
	}
	row = append(row, '}')
	return l.run("WITH conflict(found) AS (SELECT EXISTS(SELECT 1 FROM events WHERE repo=?1->>'repo' AND commit_hash=?1->>'commit_hash')) "+
		"INSERT INTO events(time,actor,summary,repo,branch,commit_hash,work_item_id) SELECT ?1->>'time',?1->>'actor',"+
		"(?1->>'summary') || CASE WHEN found THEN ' [source commit ' || (?1->>'commit_hash') || ']' ELSE '' END,"+
		"?1->>'repo',?1->>'branch',CASE WHEN NOT found THEN ?1->>'commit_hash' END,?2 FROM conflict", string(row), item)
}

// ImportDependency adds a packet's dependency of item.
func (l *Ledger) ImportDependency(item, home string, target int64) error {
	return l.run("INSERT INTO edges(item,home,target) VALUES(?,?,?)", item, home, strconv.FormatInt(target, 10))
}

// AddArrival records an accepted item: its claim generation and the receipt
// with the digest of the packet.
func (l *Ledger) AddArrival(receipt, item, digest string, generation int64) error {
	if err := l.run("INSERT INTO claims(item,generation) VALUES(?,?)", item, strconv.FormatInt(generation, 10)); err != nil {
		return err
	}
	return l.run("INSERT INTO arrivals(receipt,item,digest) VALUES(?,?,?)", receipt, item, digest)
}

// AddAcceptEvent records the acceptance of item.
func (l *Ledger) AddAcceptEvent(at, summary, item string) error {
	return l.run("INSERT INTO events(time,actor,summary,work_item_id) VALUES(?,'human',?,?)", at, summary, item)
}
