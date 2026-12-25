package ledger

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/store"
)

// casefold holds, after a header line, every character whose full case folding
// differs from it, and that folding.
//
//go:embed casefold.tsv
var casefold string

var folds = sync.OnceValue(func() map[rune]string {
	table := map[rune]string{}
	_, rows, _ := strings.Cut(casefold, "\n")
	for line := range strings.SplitSeq(rows, "\n") {
		if from, to, ok := strings.Cut(line, "\t"); ok {
			r, _ := utf8.DecodeRuneInString(from)
			table[r] = to
		}
	}
	return table
})

func fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		if to, ok := folds()[r]; ok {
			b.WriteString(to)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// matches reports whether any string or integer in v holds term, ignoring
// case. Keys are not searched.
func matches(v jsontext.Value, term string) bool {
	switch v.Kind {
	case jsontext.Object:
		return slices.ContainsFunc(v.Members, func(m jsontext.Member) bool { return matches(m.Value, term) })
	case jsontext.Array:
		return slices.ContainsFunc(v.Items, func(item jsontext.Value) bool { return matches(item, term) })
	case jsontext.String:
		return strings.Contains(fold(v.Text), term)
	case jsontext.Int:
		return strings.Contains(strconv.FormatInt(v.Int, 10), term)
	}
	return false
}

// filter keeps the work items and events that hold search.
func filter(document *jsontext.Value, search string) error {
	if search == "" {
		return nil
	}
	if !utf8.ValidString(search) {
		return ErrInvalidUTF8
	}
	term := fold(search)
	for _, key := range []string{"work_items", "events"} {
		rows := document.Get(key)
		rows.Items = slices.DeleteFunc(rows.Items, func(v jsontext.Value) bool { return !matches(v, term) })
	}
	return nil
}

// query reads one document of the ledger at, after its receipts.
func (e *Env) query(at Location, read func(*store.Ledger) (string, error)) (jsontext.Value, error) {
	var text string
	at.reads = true
	err := e.with(at, false, func(_ Paths, db *store.Ledger) (err error) {
		text, err = read(db)
		return err
	})
	if err != nil {
		return jsontext.Value{}, err
	}
	return parseDocument(text)
}

// List is the list document: the items still in play, or with all every item.
func (e *Env) List(at Location, all bool) (jsontext.Value, error) {
	return e.query(at, func(db *store.Ledger) (string, error) { return db.List(all) })
}

// History is the history document of one item or of all, or with unattached
// the events of none, filtered by search.
func (e *Env) History(at Location, item *int64, unattached bool, search string) (jsontext.Value, error) {
	document, err := e.query(at, func(db *store.Ledger) (string, error) { return db.History(item, unattached) })
	if err != nil {
		return document, err
	}
	return document, filter(&document, search)
}

// Export writes the whole ledger to out, or to a dated file in the ledger's
// directory when out is nil, and returns the path.
func (e *Env) Export(at Location, out *string) (string, error) {
	p, err := e.Paths(at)
	if err != nil {
		return "", err
	}
	db, err := e.open(p, false)
	if err != nil {
		return "", err
	}
	defer db.Close()
	stamp, err := db.ExportStamp()
	if err != nil {
		return "", err
	}
	dest := p.Dir + "/export-" + stamp + ".json"
	if out != nil {
		dest = *out
	}
	if err := e.checkExportPath(p, dest); err != nil {
		return "", err
	}
	document, err := db.Export()
	if err != nil {
		return "", err
	}
	if err := db.Commit(); err != nil {
		return "", err
	}
	return dest, e.writeJSON(dest, document)
}
