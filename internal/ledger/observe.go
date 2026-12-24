package ledger

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/store"
)

// githubCommitter commits the merges GitHub makes, which are not work. A
// commit with one parent and this committer (the web editor) is.
const githubCommitter = "noreply@github.com"

const logFormat = "--format=%H%x09%ct%x09%ce%x09%P%x09%s"

// maxParallel is the most clones a scan reads at once.
const maxParallel = 8

// scanResult is what one repository's scan did.
type scanResult struct {
	clone    string
	baseline bool
	recorded int64
	failure  string
}

// branches are the local branches of a clone and the commit each points at.
func (e *Env) branches(clone string) ([]store.Head, error) {
	out, err := e.git(clone, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var heads []store.Head
	for line := range strings.SplitSeq(out, "\n") {
		if commit, ref, ok := strings.Cut(line, " "); ok {
			heads = append(heads, store.Head{Branch: strings.TrimPrefix(ref, "refs/heads/"), Commit: commit})
		}
	}
	return heads, nil
}

// checkouts is, by branch, the worktree that has it checked out.
func (e *Env) checkouts(clone string) (map[string]string, error) {
	out, err := e.git(clone, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	where := map[string]string{}
	path := ""
	for line := range strings.SplitSeq(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "worktree "); ok {
			path = rest
		} else if branch, ok := strings.CutPrefix(line, "branch refs/heads/"); ok && path != "" {
			if real, err := realPath(e.abs(path)); err == nil {
				where[branch] = real
			}
		}
	}
	return where, nil
}

type commit struct {
	hash, committer, subject string
	time                     int64
	parents                  []string
}

// newCommits are the commits reachable from heads and from none of seen,
// oldest first, from one Git process.
func (e *Env) newCommits(clone string, heads, seen []string) ([]commit, error) {
	log := func(seen []string) (string, error) {
		args := append([]string{"log", "--topo-order", "--reverse", logFormat}, heads...)
		for _, sha := range seen {
			args = append(args, "^"+sha)
		}
		return e.git(clone, append(args, "--")...)
	}
	out, err := log(seen)
	if err != nil {
		// A head the previous scan saw may be gone from the clone.
		var kept []string
		for _, sha := range seen {
			if _, err := e.git(clone, "rev-parse", "--verify", "--quiet", sha+"^{commit}"); err == nil {
				kept = append(kept, sha)
			}
		}
		if out, err = log(kept); err != nil {
			return nil, err
		}
	}
	var commits []commit
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.SplitN(line, "\t", 5)
		if len(fields) < 4 {
			continue
		}
		stamp, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, errInvalidCharacter
		}
		c := commit{hash: fields[0], time: stamp, committer: fields[2], parents: strings.Fields(fields[3])}
		if len(fields) == 5 {
			c.subject = fields[4]
		}
		commits = append(commits, c)
	}
	return commits, nil
}

// byBranch puts each new commit under the first moved branch, in name order,
// that reaches it, a branch's commits oldest first, without GitHub's merges.
func byBranch(commits []commit, moved []store.Head, where map[string]string, clone string) []store.ScannedCommit {
	index := map[string]int{}
	for i, c := range commits {
		index[c.hash] = i
	}
	moved = slices.Clone(moved)
	slices.SortFunc(moved, func(a, b store.Head) int { return strings.Compare(a.Branch, b.Branch) })
	taken := make([]bool, len(commits))
	var rows []store.ScannedCommit
	for _, head := range moved {
		var mine, todo []int
		if i, ok := index[head.Commit]; ok {
			todo = append(todo, i)
		}
		for len(todo) > 0 {
			i := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if taken[i] {
				continue
			}
			taken[i] = true
			mine = append(mine, i)
			for _, parent := range commits[i].parents {
				if j, ok := index[parent]; ok {
					todo = append(todo, j)
				}
			}
		}
		slices.Sort(mine)
		repo, ok := where[head.Branch]
		if !ok {
			repo = clone
		}
		for _, i := range mine {
			c := commits[i]
			if len(c.parents) > 1 && c.committer == githubCommitter {
				continue
			}
			rows = append(rows, store.ScannedCommit{Hash: c.hash, Time: c.time, Subject: c.subject, Branch: head.Branch, Repo: repo})
		}
	}
	return rows
}

// reading is what the Git processes of one clone said.
type reading struct {
	heads   []store.Head
	moved   []store.Head // those that differ from the previous scan
	idle    bool         // a later scan found nothing to record
	where   map[string]string
	commits []commit
}

// readGit runs the Git processes of one clone's scan; it touches no database,
// so clones can be read at the same time. When no head moved since the
// previous scan, reading them is the only process.
func (e *Env) readGit(clone string, scanned bool, previous []store.Head) (r reading, err error) {
	if r.heads, err = e.branches(clone); err != nil {
		return r, err
	}
	before := map[string]string{}
	for _, old := range previous {
		before[old.Branch] = old.Commit
	}
	for _, head := range r.heads {
		if old, ok := before[head.Branch]; !ok || old != head.Commit {
			r.moved = append(r.moved, head)
		}
	}
	if r.idle = scanned && len(r.moved) == 0 && len(r.heads) == len(previous); r.idle {
		return r, nil
	}
	if r.where, err = e.checkouts(clone); err != nil {
		return r, err
	}
	if scanned && len(r.moved) > 0 {
		unique := func(heads []store.Head) []string {
			var commits []string
			for _, head := range heads {
				if !slices.Contains(commits, head.Commit) {
					commits = append(commits, head.Commit)
				}
			}
			return commits
		}
		r.commits, err = e.newCommits(clone, unique(r.moved), unique(previous))
	}
	return r, err
}

// previousHeads are the heads the previous scan saw in clone.
func previousHeads(db *store.Ledger, clone string) ([]store.Head, error) {
	saved, err := db.Heads(clone)
	if err != nil {
		return nil, err
	}
	v, err := jsontext.Parse([]byte(saved))
	if err != nil {
		return nil, err
	}
	heads := make([]store.Head, len(v.Items))
	for i, pair := range v.Items {
		if len(pair.Items) != 2 {
			return nil, ErrUnexpectedToken
		}
		if heads[i].Branch, err = typedString(pair.Items[0]); err != nil {
			return nil, err
		}
		if heads[i].Commit, err = typedString(pair.Items[1]); err != nil {
			return nil, err
		}
	}
	return heads, nil
}

// apply records what r found in clone.
func apply(db *store.Ledger, clone string, scanned bool, r reading) (scanResult, error) {
	result := scanResult{clone: clone}
	if r.idle {
		return result, db.MarkScanned(clone)
	}
	// Know each worktree's clone while it exists, for commits recorded after it
	// is gone.
	for _, path := range r.where {
		if err := db.SetClone(path, clone); err != nil {
			return result, err
		}
	}
	if scanned && len(r.moved) > 0 {
		if rows := byBranch(r.commits, r.moved, r.where, clone); len(rows) > 0 {
			recorded, err := db.RecordScanned(clone, rows)
			if err != nil {
				return result, err
			}
			result.recorded = recorded
		}
	}
	if err := db.ReplaceHeads(clone, r.heads); err != nil {
		return result, err
	}
	result.baseline = !scanned
	return result, db.MarkScanned(clone)
}

type job struct {
	clone    string
	scanned  bool
	previous []store.Head
	reading  reading
	err      error // this clone's alone
}

// scan scans every tracked repository, or with only the clone of that path. A
// repository that cannot be read is reported and does not stop the rest.
func (e *Env) scan(db *store.Ledger, only *string) ([]scanResult, error) {
	listed, err := db.Tracked()
	if err != nil {
		return nil, err
	}
	tracked, err := jsontext.Parse([]byte(listed))
	if err != nil {
		return nil, err
	}
	wanted := ""
	if only != nil {
		// A tracked clone's own path needs no Git process.
		wanted = resolve(*only)
		if !slices.ContainsFunc(tracked.Items, func(v jsontext.Value) bool { return v.Get("clone").Text == wanted }) {
			if wanted, err = e.cloneOf(*only); err != nil {
				wanted = *only
			}
		}
	}
	var jobs []*job
	for _, repo := range tracked.Items {
		j := &job{clone: repo.Get("clone").Text, scanned: repo.Get("scanned").Kind != jsontext.Null}
		if only != nil && j.clone != wanted {
			continue
		}
		j.previous, j.err = previousHeads(db, j.clone)
		jobs = append(jobs, j)
	}
	if len(jobs) == 0 && only != nil {
		return nil, ErrNotTracked
	}
	// The Git processes run in parallel; the database is written one clone at a
	// time.
	var wait sync.WaitGroup
	slots := make(chan struct{}, maxParallel)
	for _, j := range jobs {
		if j.err != nil {
			continue
		}
		slots <- struct{}{}
		wait.Go(func() {
			defer func() { <-slots }()
			j.reading, j.err = e.readGit(j.clone, j.scanned, j.previous)
		})
	}
	wait.Wait()
	results := make([]scanResult, 0, len(jobs))
	for _, j := range jobs {
		var result scanResult
		// A savepoint keeps a failed scan from leaving half of itself.
		err := db.Savepoint(func() (err error) {
			if j.err != nil {
				return j.err
			}
			result, err = apply(db, j.clone, j.scanned, j.reading)
			return err
		})
		if err != nil {
			var database *store.DatabaseError
			if errors.As(err, &database) {
				fmt.Fprintf(e.Stderr, "error: planar: %s\n", database.Message)
			}
			result = scanResult{clone: j.clone, failure: ErrorName(err)}
		}
		results = append(results, result)
	}
	return results, nil
}

// RepoAdd tracks the clone path belongs to and returns it.
func (e *Env) RepoAdd(at Location, path string) (clone string, err error) {
	err = e.with(at, true, func(_ Paths, db *store.Ledger) error {
		resolved, err := e.canonical(resolve(e.Cwd, path))
		if err != nil {
			return err
		}
		if clone, err = e.cloneOf(resolved); err != nil {
			return ErrNotARepository
		}
		if err := db.AddRepository(clone); err != nil {
			return err
		}
		// The baseline is taken here, so no commit made before the first scan
		// is lost.
		unscanned, err := db.Unscanned(clone)
		if err != nil || !unscanned {
			return err
		}
		previous, err := previousHeads(db, clone)
		if err != nil {
			return err
		}
		r, err := e.readGit(clone, false, previous)
		if err != nil {
			return err
		}
		_, err = apply(db, clone, false, r)
		return err
	})
	return clone, err
}

// RepoRemove stops tracking the clone path belongs to; its recorded commits
// stay.
func (e *Env) RepoRemove(at Location, path string) (clone string, err error) {
	at.reads = true
	err = e.with(at, true, func(_ Paths, db *store.Ledger) error {
		resolved, err := e.canonical(resolve(e.Cwd, path))
		if err != nil {
			return err
		}
		// A clone that is gone is named by the path it was added under.
		if clone, err = e.cloneOf(resolved); err != nil {
			clone = resolve(resolved)
		}
		removed, err := db.RemoveRepository(clone)
		if err == nil && !removed {
			return ErrNotTracked
		}
		return err
	})
	return clone, err
}

// RepoList is the document of the tracked repositories.
func (e *Env) RepoList(at Location) (jsontext.Value, error) {
	at.reads = true
	var text string
	err := e.with(at, true, func(_ Paths, db *store.Ledger) (err error) {
		text, err = db.Repositories()
		return err
	})
	if err != nil {
		return jsontext.Value{}, err
	}
	return parseDocument(text)
}

// Sync scans every tracked repository, or the clone of repo, and returns what
// each scan did.
func (e *Env) Sync(at Location, repo *string) (jsontext.Value, error) {
	at.reads = true
	var results []scanResult
	err := e.with(at, true, func(_ Paths, db *store.Ledger) error {
		var only *string
		if repo != nil {
			resolved, err := e.canonical(resolve(e.Cwd, *repo))
			if err != nil {
				return err
			}
			only = &resolved
		}
		var err error
		results, err = e.scan(db, only)
		return err
	})
	if err != nil {
		return jsontext.Value{}, err
	}
	rows := jsontext.NewArray()
	total := int64(0)
	for _, r := range results {
		failure := jsontext.Value{}
		if r.failure != "" {
			failure = jsontext.NewString(r.failure)
		}
		rows.Items = append(rows.Items, jsontext.NewObject(
			jsontext.Member{Key: "clone", Value: jsontext.NewString(r.clone)},
			jsontext.Member{Key: "baseline", Value: jsontext.NewBool(r.baseline)},
			jsontext.Member{Key: "recorded", Value: jsontext.NewInt(r.recorded)},
			jsontext.Member{Key: "error", Value: failure},
		))
		total += r.recorded
	}
	return jsontext.NewObject(
		jsontext.Member{Key: "repositories", Value: rows},
		jsontext.Member{Key: "recorded", Value: jsontext.NewInt(total)},
	), nil
}

// FactSet records what source says of key.
func (e *Env) FactSet(at Location, key, value, source string, observed bool) error {
	return e.with(at, true, func(_ Paths, db *store.Ledger) error {
		if strings.Trim(key, " \t\r\n") == "" || strings.Trim(source, " \t\r\n") == "" {
			return ErrEmptyFactName
		}
		return db.SetFact(key, source, value, observed)
	})
}

// FactUnset removes what source says of key.
func (e *Env) FactUnset(at Location, key, source string) error {
	at.reads = true
	return e.with(at, true, func(_ Paths, db *store.Ledger) error {
		removed, err := db.UnsetFact(key, source)
		if err == nil && !removed {
			return ErrNoSuchFact
		}
		return err
	})
}

// Facts is the facts document of key, or of all keys when key is ""; with
// driftOnly, of the keys whose sources disagree.
func (e *Env) Facts(at Location, key string, driftOnly bool) (jsontext.Value, error) {
	at.reads = true
	var text string
	err := e.with(at, true, func(_ Paths, db *store.Ledger) (err error) {
		text, err = db.Facts(key, driftOnly)
		return err
	})
	if err != nil {
		return jsontext.Value{}, err
	}
	return parseDocument(`{"facts":` + text + `}`)
}
