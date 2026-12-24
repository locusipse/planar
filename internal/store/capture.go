package store

// IngestReceipt records one commit receipt, a JSON object with repo, clone,
// commit_hash, branch, summary and time. The caller has checked its shape.
// A commit already captured and a receipt without a clone are accepted.
func (l *Ledger) IngestReceipt(receipt []byte) error {
	row := string(receipt)
	if err := l.run("INSERT INTO captured_commits(repo,commit_hash,branch,summary,time) SELECT json_extract(?1,'$.repo'),json_extract(?1,'$.commit_hash'),json_extract(?1,'$.branch'),json_extract(?1,'$.summary'),json_extract(?1,'$.time') ON CONFLICT(repo,commit_hash) DO NOTHING", row); err != nil {
		return err
	}
	return l.run("INSERT INTO clones(path,clone) SELECT json_extract(?1,'$.repo'),json_extract(?1,'$.clone') WHERE json_extract(?1,'$.clone') IS NOT NULL ON CONFLICT(path) DO UPDATE SET clone=excluded.clone", row)
}

// RecordCaptured adds an unclaimed event for every captured commit that no
// event of its clone holds.
func (l *Ledger) RecordCaptured() error {
	return l.exec("INSERT INTO events(time,repo,branch,commit_hash,actor,summary) SELECT time,repo,branch,commit_hash,'unclaimed',summary FROM captured_commits AS n WHERE NOT EXISTS (SELECT 1 FROM events AS e WHERE e.commit_hash=n.commit_hash AND coalesce((SELECT clone FROM clones WHERE path=e.repo),e.repo)=coalesce((SELECT clone FROM clones WHERE path=n.repo),n.repo)) ORDER BY time,rowid ON CONFLICT(repo,commit_hash) DO NOTHING")
}

// SetClone records the clone a checkout belongs to.
func (l *Ledger) SetClone(path, clone string) error {
	return l.run("INSERT INTO clones(path,clone) VALUES(?1,?2) ON CONFLICT(path) DO UPDATE SET clone=excluded.clone", path, clone)
}

// CloneOf is the recorded clone of a checkout path, or "".
func (l *Ledger) CloneOf(path string) (string, error) {
	return l.scalar("SELECT clone FROM clones WHERE path=?1", path)
}

// Timestamp is the current UTC time as the ledger stores it, for a command
// that opens no ledger.
func Timestamp() (string, error) {
	clock, err := connect(":memory:")
	if err != nil {
		return "", err
	}
	defer clock.Close()
	return clock.Now()
}
