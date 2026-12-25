package ledger

import (
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/store"
)

const (
	errInvalidCharacter = store.Error("InvalidCharacter")
	errInvalidNumber    = store.Error("InvalidNumber")
)

// ledgerUUID writes a UUID in its lowercase 8-4-4-4-12 form.
func ledgerUUID(input string) (string, error) {
	s := strings.TrimPrefix(input, "urn:uuid:")
	if len(s) >= 2 && s[0] == '{' && s[len(s)-1] == '}' {
		s = s[1 : len(s)-1]
	}
	digits := strings.ToLower(strings.ReplaceAll(s, "-", ""))
	if len(digits) != 32 || strings.Trim(digits, "0123456789abcdef") != "" {
		return "", ErrInvalidLedgerUUID
	}
	return digits[:8] + "-" + digits[8:12] + "-" + digits[12:16] + "-" + digits[16:20] + "-" + digits[20:], nil
}

// prepare gives up authority over an item and returns its transfer packet.
// An item that already left for the same home returns the packet it left with.
func prepare(db *store.Ledger, w *store.Work, args store.WorkArgs) (string, error) {
	if args.Item == nil || args.To == nil {
		return "", ErrUsage
	}
	source, err := db.Identity()
	if err != nil {
		return "", err
	}
	destination, err := ledgerUUID(*args.To)
	if err != nil {
		return "", err
	}
	if source == destination {
		return "", ErrSameLedger
	}
	item := strconv.FormatInt(*args.Item, 10)
	prior, err := db.Departure(item)
	if err != nil {
		return "", err
	}
	if prior != "" {
		if prior != destination {
			return "", ErrAuthorityTransferred
		}
		return db.DeparturePacket(item)
	}
	if err := w.Guard(); err != nil {
		return "", err
	}
	receipt, err := db.NewUUID()
	if err != nil {
		return "", err
	}
	actor := "human"
	if args.Holder != nil {
		actor = *args.Holder
	}
	if err := db.DropClaim(item); err != nil {
		return "", err
	}
	if err := db.AddItemEvent(w.At, actor, "Transferred authority to "+destination+" ("+receipt+")", item); err != nil {
		return "", err
	}
	packet, err := db.BuildPacket(receipt, source, destination, item)
	if err != nil {
		return "", err
	}
	return packet, db.SaveDeparture(item, destination, packet)
}

type reference struct {
	home   string
	target int64
}

type link struct{ kind, target, added string }

type packet struct {
	version, generation, id      int64
	receipt, source, destination string
	item                         store.ImportedItem
	links                        []link
	events                       []store.ImportedEvent
	dependencies                 []reference
	parent                       *reference
}

func decodeReference(v jsontext.Value, r *reference) error {
	return object(v, into("home", &r.home), intoInt("target", &r.target))
}

func decodePacket(v jsontext.Value) (p packet, err error) {
	item := &p.item
	err = object(v,
		intoInt("version", &p.version),
		into("receipt", &p.receipt),
		into("source", &p.source),
		into("destination", &p.destination),
		intoInt("generation", &p.generation),
		field{name: "work_item", decode: func(v jsontext.Value) error {
			return object(v, intoInt("id", &p.id), into("title", &item.Title), into("status", &item.Status),
				into("repos", &item.Repos), into("prs", &item.PRs), into("next_step", &item.NextStep),
				into("created", &item.Created), into("updated", &item.Updated))
		}},
		list("links", &p.links, func(v jsontext.Value, l *link) error {
			return object(v, into("kind", &l.kind), into("target", &l.target), into("added", &l.added))
		}),
		list("events", &p.events, func(v jsontext.Value, e *store.ImportedEvent) error {
			return object(v, into("time", &e.Time), into("actor", &e.Actor), into("summary", &e.Summary),
				orNull("repo", &e.Repo), orNull("branch", &e.Branch), orNull("commit_hash", &e.CommitHash))
		}),
		list("dependencies", &p.dependencies, decodeReference),
		field{name: "parent", optional: true, decode: func(v jsontext.Value) error {
			if v.Kind == jsontext.Null {
				return nil
			}
			p.parent = &reference{}
			return decodeReference(v, p.parent)
		}},
	)
	return p, err
}

// accept takes authority over the item of the packet in file and returns its
// new ID. A packet accepted before returns the ID it was given then.
func (e *Env) accept(db *store.Ledger, w *store.Work, file string) (string, error) {
	data, err := os.ReadFile(e.abs(file))
	if err != nil {
		return "", err
	}
	value, err := jsontext.Parse(data)
	if err != nil {
		return "", err
	}
	p, err := decodePacket(value)
	if err != nil {
		return "", err
	}
	if value.Get("version").Kind != jsontext.Int || p.version != 1 {
		return "", ErrWrongDestination
	}
	home, err := db.Identity()
	if err != nil {
		return "", err
	}
	if p.destination != home {
		return "", ErrWrongDestination
	}
	receipt, err := ledgerUUID(p.receipt)
	if err != nil {
		return "", err
	}
	source, err := ledgerUUID(p.source)
	if err != nil {
		return "", err
	}
	if source == p.destination {
		return "", ErrSameLedger
	}
	digest, err := payloadDigest(value, nil)
	if err != nil {
		return "", err
	}
	prior, accepted, err := db.Arrival(receipt)
	if err != nil {
		return "", err
	}
	if accepted != "" {
		if accepted != digest {
			return "", ErrReceiptContentChanged
		}
		return prior, nil
	}
	if value.Get("generation").Kind != jsontext.Int || p.generation < 0 {
		return "", ErrInvalidGeneration
	}
	if p.generation == math.MaxInt64 {
		return "", ErrOverflow
	}
	for _, refs := range []string{p.item.Repos, p.item.PRs} {
		if err := stringList(refs); err != nil {
			return "", err
		}
	}
	item, err := db.ImportItem(p.item)
	if err != nil {
		return "", err
	}
	for _, l := range p.links {
		if err := db.ImportLink(item, l.kind, l.target, l.added); err != nil {
			return "", err
		}
	}
	for _, event := range p.events {
		if err := db.ImportEvent(item, event); err != nil {
			return "", err
		}
	}
	// A reference to this home is stored as a local one.
	local := func(home string) string {
		if home == p.destination {
			return ""
		}
		return home
	}
	if p.parent != nil {
		id, err := strconv.ParseInt(item, 10, 64)
		if err != nil {
			return "", err
		}
		args := store.NewWorkArgs()
		args.Item, args.TargetID, args.ExternalHome = &id, &p.parent.target, local(p.parent.home)
		if _, err := e.execute(db, PartOf, args); err != nil {
			return "", err
		}
	}
	for _, d := range p.dependencies {
		if err := db.ImportDependency(item, local(d.home), d.target); err != nil {
			return "", err
		}
	}
	if err := db.AddArrival(receipt, item, digest, p.generation+1); err != nil {
		return "", err
	}
	summary := "Accepted authority from " + source + "#" + strconv.FormatInt(p.id, 10) + " (" + receipt + ")"
	return item, db.AddAcceptEvent(w.At, summary, item)
}
