package ledger

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/store"
)

// CaptureHead writes a receipt for the commit at HEAD of the current
// directory. It opens no ledger.
func (e *Env) CaptureHead(at Location) error {
	p, err := e.Paths(at)
	if err != nil {
		return err
	}
	repo, err := e.child("git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	clone, err := e.cloneOf(".")
	if err != nil {
		return err
	}
	hash, err := e.child("git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	branch, err := e.child("git", "branch", "--show-current")
	if err != nil {
		return err
	}
	subject, err := e.child("git", "show", "-s", "--format=%s", hash)
	if err != nil {
		return err
	}
	stamp, err := store.Timestamp()
	if err != nil {
		return err
	}
	text := jsontext.NewString
	head := jsontext.Value{}
	if branch != "" {
		head = text(branch)
	}
	row := jsontext.Append(nil, jsontext.NewObject(
		jsontext.Member{Key: "repo", Value: text(repo)},
		jsontext.Member{Key: "clone", Value: text(clone)},
		jsontext.Member{Key: "commit_hash", Value: text(hash)},
		jsontext.Member{Key: "branch", Value: head},
		jsontext.Member{Key: "summary", Value: text(subject)},
		jsontext.Member{Key: "time", Value: text(stamp)},
	))
	if err := store.MkdirAll(p.Pending, 0o755); err != nil {
		return err
	}
	var random [16]byte
	rand.Read(random[:])
	// The sortable 20-digit nanosecond prefix every publisher writes.
	name := fmt.Sprintf("%020d-%x.json", time.Now().UnixNano(), random)
	return atomicFile(filepath.Join(p.Pending, name), row, os.Link)
}

// checkReceipt requires the members a receipt has, each a string; branch may
// be null and clone may also be absent. A string may be written as an array of
// its bytes. Unknown members are ignored.
func checkReceipt(data []byte) error {
	v, err := jsontext.ParseLoose(data)
	if err != nil {
		return err
	}
	if v.Kind != jsontext.Object {
		return ErrUnexpectedToken
	}
	fields := []string{"repo", "clone", "commit_hash", "branch", "summary", "time"}
	for _, key := range v.Repeated {
		if slices.Contains(fields, key) {
			return jsontext.ErrDuplicate
		}
	}
	for _, member := range v.Members {
		if !slices.Contains(fields, member.Key) {
			continue
		}
		if member.Value.Kind == jsontext.Null && (member.Key == "clone" || member.Key == "branch") {
			continue
		}
		if _, err := typedString(member.Value); err != nil {
			return err
		}
	}
	for _, key := range fields {
		if key != "clone" && v.Get(key) == nil {
			return ErrMissingField
		}
	}
	return nil
}

// drain records the pending receipts and commits, then starts the next
// transaction, immediate for a command that will change the ledger.
func drain(db *store.Ledger, pending string, writing bool) error {
	if err := store.MkdirAll(pending, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(pending)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(pending, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := checkReceipt(data); err != nil {
			return err
		}
		if err := db.IngestReceipt(data); err != nil {
			return err
		}
	}
	if err := db.RecordCaptured(); err != nil {
		return err
	}
	// The queue is acknowledged only after the rows survive a process exit.
	if err := db.Commit(); err != nil {
		return err
	}
	for _, name := range names {
		if err := os.Remove(filepath.Join(pending, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return db.Begin(writing)
}

// open opens the ledger and drains its receipts. The caller commits and
// closes.
func (e *Env) open(p Paths, writing bool) (*store.Ledger, error) {
	if p.Absent {
		return store.OpenEmpty()
	}
	db, err := store.Open(p.File, false)
	if err != nil {
		return nil, err
	}
	if err := drain(db, p.Pending, writing); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// with runs action on the ledger at, after its receipts, and commits.
func (e *Env) with(at Location, writing bool, action func(Paths, *store.Ledger) error) error {
	p, err := e.Paths(at)
	if err != nil {
		return err
	}
	db, err := e.open(p, writing)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := action(p, db); err != nil {
		return err
	}
	return db.Commit()
}

// Migrate applies every pending migration, or with down reverts the latest.
func (e *Env) Migrate(at Location, down bool) error {
	p, err := e.Paths(at)
	if err != nil {
		return err
	}
	db, err := store.Open(p.File, down)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.Commit()
}
