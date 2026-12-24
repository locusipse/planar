package store

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed sql/export.sql
var exportSQL string

// snapshotColumns are the tables an export holds and their columns.
var snapshotColumns = map[string][]string{
	"work_items": {"id", "title", "status", "repos", "prs", "next_step", "created", "updated"},
	"events":     {"id", "time", "repo", "branch", "commit_hash", "actor", "summary", "work_item_id"},
	"links":      {"id", "work_item_id", "kind", "target", "added"},
	"claims":     {"item", "generation", "holder", "expires"},
	"edges":      {"item", "home", "target"},
	"parents":    {"item", "home", "target"},
	"departures": {"item", "destination", "packet"},
	"arrivals":   {"receipt", "item", "digest"},
}

// Export is the whole ledger as one JSON document.
func (l *Ledger) Export() (string, error) { return l.scalar(exportSQL) }

// ExportStamp is the current time as an export's file name holds it.
func (l *Ledger) ExportStamp() (string, error) {
	return l.scalar("SELECT strftime('%Y-%m-%dT%H-%M-%SZ','now')")
}

// CanonicalTimestamp is value as SQLite writes that time, or "" when it is not
// a time.
func (l *Ledger) CanonicalTimestamp(value string) (string, error) {
	return l.scalar("SELECT strftime('%Y-%m-%dT%H:%M:%SZ', ?, '+0 seconds')", value)
}

// ImportDigest is the digest of the export this ledger was loaded from, or "".
func (l *Ledger) ImportDigest() (string, error) {
	return l.scalar("SELECT value FROM settings WHERE key='workspace_import'")
}

// SetImportDigest records it.
func (l *Ledger) SetImportDigest(digest string) error {
	return l.run("INSERT INTO settings VALUES('workspace_import',?)", digest)
}

// SetHome stores a restored home. A ledger that already has one refuses.
func (l *Ledger) SetHome(home string) error {
	return l.run("INSERT INTO settings VALUES('home',?)", home)
}

// Occupied reports whether the ledger has any work item, event or link.
func (l *Ledger) Occupied() (bool, error) {
	value, err := l.scalar("SELECT EXISTS(SELECT 1 FROM work_items UNION ALL SELECT 1 FROM events UNION ALL SELECT 1 FROM links)")
	return value != "0", err
}

// InsertRows loads rows, a JSON array of objects, into an exported table.
func (l *Ledger) InsertRows(table string, rows []byte) error {
	columns, ok := snapshotColumns[table]
	if !ok {
		return fmt.Errorf("unknown table %q", table)
	}
	fields := make([]string, len(columns))
	for i, column := range columns {
		fields[i] = "json_extract(value,'$." + column + "')"
	}
	return l.run("INSERT INTO "+table+"("+strings.Join(columns, ",")+") SELECT "+strings.Join(fields, ",")+" FROM json_each(?)", string(rows))
}
