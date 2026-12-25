package store

import (
	_ "embed"
	"strconv"

	"github.com/locusipse/planar/internal/jsontext"
)

var (
	//go:embed sql/record_commits.sql
	recordCommitsSQL string
	//go:embed sql/facts.sql
	factsSQL string
)

// AddRepository tracks clone; one already tracked is kept.
func (l *Ledger) AddRepository(clone string) error {
	return l.run("INSERT INTO repositories(clone,added) VALUES(?1,strftime('%FT%TZ','now')) ON CONFLICT(clone) DO NOTHING", clone)
}

// Unscanned reports whether clone is tracked and has had no scan.
func (l *Ledger) Unscanned(clone string) (bool, error) {
	return l.found("SELECT 1 FROM repositories WHERE clone=?1 AND scanned IS NULL", clone)
}

// RemoveRepository stops tracking clone and reports whether it was tracked.
func (l *Ledger) RemoveRepository(clone string) (bool, error) {
	if err := l.run("DELETE FROM repository_heads WHERE clone=?1", clone); err != nil {
		return false, err
	}
	return l.found("DELETE FROM repositories WHERE clone=?1 RETURNING clone", clone)
}

// Repositories is the document of the tracked repositories.
func (l *Ledger) Repositories() (string, error) {
	return l.scalar("SELECT json_object('repositories',json((SELECT json_group_array(json_object('clone',clone,'added',added,'scanned',scanned) ORDER BY clone) FROM repositories)))")
}

// Tracked is the JSON list of the tracked clones, each with clone and scanned.
func (l *Ledger) Tracked() (string, error) {
	return l.scalar("SELECT json_group_array(json_object('clone',clone,'scanned',scanned) ORDER BY clone) FROM repositories")
}

// Head is a branch and the commit it points at.
type Head struct{ Branch, Commit string }

// Heads is the JSON list of [branch, head] pairs the last scan of clone saw.
func (l *Ledger) Heads(clone string) (string, error) {
	return l.scalar("SELECT json_group_array(json_array(branch,head)) FROM repository_heads WHERE clone=?1", clone)
}

// ReplaceHeads stores the heads a scan of clone saw.
func (l *Ledger) ReplaceHeads(clone string, heads []Head) error {
	rows := []byte{'['}
	for i, head := range heads {
		if i > 0 {
			rows = append(rows, ',')
		}
		rows = jsontext.AppendString(append(rows, '['), head.Branch, false)
		rows = append(jsontext.AppendString(append(rows, ','), head.Commit, false), ']')
	}
	rows = append(rows, ']')
	if err := l.run("DELETE FROM repository_heads WHERE clone=?1", clone); err != nil {
		return err
	}
	return l.run("INSERT INTO repository_heads(clone,branch,head) SELECT ?1,j.value->>0,j.value->>1 FROM json_each(?2) AS j", clone, string(rows))
}

// MarkScanned sets the time of clone's last scan to now.
func (l *Ledger) MarkScanned(clone string) error {
	return l.run("UPDATE repositories SET scanned=strftime('%FT%TZ','now') WHERE clone=?1", clone)
}

// ScannedCommit is a commit a scan found. Time is its committer time in Unix
// seconds; Repo is the checkout it is recorded under.
type ScannedCommit struct {
	Hash    string
	Time    int64
	Subject string
	Branch  string
	Repo    string
}

// RecordScanned adds the commits the ledger has not seen in clone, in order,
// records each checkout's clone and returns the number added.
func (l *Ledger) RecordScanned(clone string, commits []ScannedCommit) (int64, error) {
	rows := []byte{'['}
	for i, c := range commits {
		if i > 0 {
			rows = append(rows, ',')
		}
		rows = jsontext.AppendString(append(rows, `{"hash":`...), c.Hash, false)
		rows = strconv.AppendInt(append(rows, `,"time":`...), c.Time, 10)
		rows = jsontext.AppendString(append(rows, `,"subject":`...), c.Subject, false)
		rows = jsontext.AppendString(append(rows, `,"branch":`...), c.Branch, false)
		rows = append(jsontext.AppendString(append(rows, `,"repo":`...), c.Repo, false), '}')
	}
	payload := string(append(rows, ']'))
	if err := l.run(recordCommitsSQL, payload, clone); err != nil {
		return 0, err
	}
	changes, err := l.scalar("SELECT changes()")
	if err != nil {
		return 0, err
	}
	added, err := strconv.ParseInt(changes, 10, 64)
	if err != nil {
		return 0, err
	}
	return added, l.run("INSERT INTO clones(path,clone) SELECT DISTINCT j.value->>'repo',?2 FROM json_each(?1) AS j WHERE true ON CONFLICT(path) DO UPDATE SET clone=excluded.clone", payload, clone)
}

// SetFact records what source says of key. An unchanged value keeps the time
// it was set.
func (l *Ledger) SetFact(key, source, value string, observed bool) error {
	flag := "0"
	if observed {
		flag = "1"
	}
	return l.run(`INSERT INTO facts("key",source,value,observed,set_at) VALUES(?1,?2,?3,?4,strftime('%FT%TZ','now'))
ON CONFLICT("key",source) DO UPDATE SET value=excluded.value, observed=excluded.observed,
set_at=CASE WHEN facts.value=excluded.value AND facts.observed=excluded.observed THEN facts.set_at ELSE excluded.set_at END`,
		key, source, value, flag)
}

// UnsetFact removes what source says of key and reports whether it said any.
func (l *Ledger) UnsetFact(key, source string) (bool, error) {
	return l.found(`DELETE FROM facts WHERE "key"=?1 AND source=?2 RETURNING 1`, key, source)
}

// Facts is the JSON array of the facts of key, or of all keys when key is "";
// with driftOnly, of the keys whose sources disagree.
func (l *Ledger) Facts(key string, driftOnly bool) (string, error) {
	only := ""
	if driftOnly {
		only = "drift"
	}
	found, err := l.scalar(factsSQL, key, only)
	if err == nil && found == "" {
		return "[]", nil
	}
	return found, err
}
