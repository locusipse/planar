package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"slices"
	"strconv"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/store"
)

type columnKind int

const (
	idColumn columnKind = iota
	integerColumn
	textColumn
	timestampColumn
	stringsColumn
	optionalText
	optionalID
)

type column struct {
	name string
	kind columnKind
}

// tables are the tables of an export, in the order they are checked and
// loaded.
var tables = []struct {
	name     string
	required bool
	columns  []column
}{
	{"work_items", true, []column{{"id", idColumn}, {"title", textColumn}, {"status", textColumn}, {"repos", stringsColumn}, {"prs", stringsColumn}, {"next_step", textColumn}, {"created", timestampColumn}, {"updated", timestampColumn}}},
	{"events", true, []column{{"id", idColumn}, {"time", timestampColumn}, {"repo", optionalText}, {"branch", optionalText}, {"commit_hash", optionalText}, {"actor", textColumn}, {"summary", textColumn}, {"work_item_id", optionalID}}},
	{"links", true, []column{{"id", idColumn}, {"work_item_id", idColumn}, {"kind", textColumn}, {"target", textColumn}, {"added", timestampColumn}}},
	{"claims", false, []column{{"item", idColumn}, {"generation", integerColumn}, {"holder", optionalText}, {"expires", optionalText}}},
	{"edges", false, []column{{"item", idColumn}, {"home", textColumn}, {"target", idColumn}}},
	{"parents", false, []column{{"item", idColumn}, {"home", textColumn}, {"target", idColumn}}},
	{"departures", false, []column{{"item", idColumn}, {"destination", textColumn}, {"packet", textColumn}}},
	{"arrivals", false, []column{{"receipt", textColumn}, {"item", idColumn}, {"digest", textColumn}}},
}

func checkValue(db *store.Ledger, v jsontext.Value, kind columnKind) error {
	if v.Kind == jsontext.Null && (kind == optionalID || kind == optionalText) {
		return nil
	}
	switch kind {
	case idColumn, optionalID, integerColumn:
		if v.Kind != jsontext.Int || (kind != integerColumn && v.Int < 1) {
			return ErrInvalidInteger
		}
	default:
		if v.Kind != jsontext.String {
			return ErrInvalidString
		}
	}
	switch kind {
	case timestampColumn:
		stamp, err := db.CanonicalTimestamp(v.Text)
		if err != nil {
			return err
		}
		if len(stamp) != 20 || stamp != v.Text || stamp[:4] == "0000" {
			return ErrInvalidTimestamp
		}
	case stringsColumn:
		list, err := jsontext.Parse([]byte(v.Text))
		if err != nil {
			return err
		}
		if list.Kind != jsontext.Array || slices.ContainsFunc(list.Items, func(e jsontext.Value) bool { return e.Kind != jsontext.String }) {
			return ErrInvalidList
		}
	}
	return nil
}

// sorted appends v as imports have always digested it: keys in byte order,
// ", " and ": " as separators, and only ASCII.
func sorted(dst []byte, v jsontext.Value) ([]byte, error) {
	var err error
	switch v.Kind {
	case jsontext.Object:
		members := slices.Clone(v.Members)
		slices.SortFunc(members, func(a, b jsontext.Member) int {
			switch {
			case a.Key < b.Key:
				return -1
			case a.Key > b.Key:
				return 1
			}
			return 0
		})
		dst = append(dst, '{')
		for i, member := range members {
			if i > 0 {
				dst = append(dst, ", "...)
			}
			dst = append(jsontext.AppendString(dst, member.Key, true), ": "...)
			if dst, err = sorted(dst, member.Value); err != nil {
				return nil, err
			}
		}
		return append(dst, '}'), nil
	case jsontext.Array:
		dst = append(dst, '[')
		for i, item := range v.Items {
			if i > 0 {
				dst = append(dst, ", "...)
			}
			if dst, err = sorted(dst, item); err != nil {
				return nil, err
			}
		}
		return append(dst, ']'), nil
	case jsontext.String:
		return jsontext.AppendString(dst, v.Text, true), nil
	case jsontext.Int:
		return strconv.AppendInt(dst, v.Int, 10), nil
	case jsontext.Null:
		return append(dst, "null"...), nil
	}
	return nil, ErrInvalidValue
}

// payloadDigest is the SHA-256 of payload, or with a home of [home, payload].
func payloadDigest(payload jsontext.Value, home *jsontext.Value) (string, error) {
	if home != nil {
		payload = jsontext.NewArray(*home, payload)
	}
	encoded, err := sorted(nil, payload)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

// Load reads the export in file into an empty ledger: import, or with restore
// the only way to take an export's home. Loading the same export again changes
// nothing.
func (e *Env) Load(at Location, file string, restore bool) error {
	p, err := e.Paths(at)
	if err != nil {
		return err
	}
	db, err := store.Open(p.File, false)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := e.load(db, file, restore); err != nil {
		return err
	}
	if err := drain(db, p.Pending, false); err != nil {
		return err
	}
	return db.Commit()
}

func (e *Env) load(db *store.Ledger, file string, restore bool) error {
	data, err := os.ReadFile(e.abs(file))
	if err != nil {
		return err
	}
	root, err := jsontext.Parse(data)
	if err != nil {
		return err
	}
	if root.Kind != jsontext.Object {
		return ErrInvalidSnapshot
	}
	version := root.Get("schema_version")
	if version == nil {
		return ErrInvalidSnapshot
	}
	if version.Kind != jsontext.Int || version.Int != 1 {
		return ErrUnsupportedSnapshot
	}
	var home *jsontext.Value
	if v := root.Get("home"); v != nil && v.Kind != jsontext.Null {
		if v.Kind != jsontext.String {
			return ErrInvalidHome
		}
		if v.Text != "" {
			home = v
		}
	}
	if home != nil && !restore {
		return ErrHomeBackup
	}
	payload := jsontext.NewObject()
	for _, table := range tables {
		rows := root.Get(table.name)
		if rows == nil {
			if table.required {
				return ErrMissingTable
			}
			continue
		}
		if rows.Kind != jsontext.Array {
			return ErrInvalidTable
		}
		for _, row := range rows.Items {
			if row.Kind != jsontext.Object || len(row.Members) != len(table.columns) {
				return ErrInvalidColumns
			}
			for _, c := range table.columns {
				v := row.Get(c.name)
				if v == nil {
					return ErrInvalidColumns
				}
				if err := checkValue(db, *v, c.kind); err != nil {
					return err
				}
			}
		}
		payload.Set(table.name, *rows)
	}
	digest, err := payloadDigest(payload, home)
	if err != nil {
		return err
	}
	prior, err := db.ImportDigest()
	if err != nil || prior == digest {
		return err
	}
	occupied, err := db.Occupied()
	if err != nil {
		return err
	}
	if prior != "" || occupied {
		return ErrImportRequiresEmpty
	}
	if home != nil {
		if err := db.SetHome(home.Text); err != nil {
			return err
		}
	}
	for _, table := range payload.Members {
		if err := db.InsertRows(table.Key, jsontext.Append(nil, table.Value)); err != nil {
			return err
		}
	}
	return db.SetImportDigest(digest)
}
