package ledger

import (
	"strconv"
	"strings"

	"github.com/locusipse/planar/internal/store"
)

// Command names a work command.
type Command string

// The work commands.
const (
	Transfer     Command = "transfer"
	Accept       Command = "accept"
	New          Command = "new"
	Update       Command = "update"
	Link         Command = "link"
	Event        Command = "event"
	Claim        Command = "claim"
	Renew        Command = "renew"
	Release      Command = "release"
	Complete     Command = "complete"
	Home         Command = "home"
	PartOf       Command = "part-of"
	BlockedBy    Command = "blocked-by"
	Dependencies Command = "dependencies"
	Attach       Command = "attach"
	Attribute    Command = "attribute"
	RecordCommit Command = "record-commit"
)

// Work runs one work command in one transaction and returns its result as
// JSON. For a transfer it then writes the packet to args.Out and returns that
// path. For accept, args.Target is the packet's file. Start args from
// store.NewWorkArgs.
func (e *Env) Work(at Location, command Command, args store.WorkArgs) (string, error) {
	switch command {
	case Claim, Renew, Release, Complete:
		if args.Holder == nil || strings.Trim(*args.Holder, " \t\r\n") == "" {
			return "", ErrEmptyHolder
		}
		if args.Seconds < 1 || args.Seconds > 31536000 {
			return "", ErrInvalidLeaseDuration
		}
	}
	at.reads = command == Dependencies
	p, err := e.Paths(at)
	if err != nil {
		return "", err
	}
	packet := ""
	if command == Transfer {
		if args.Out == nil || args.To == nil {
			return "", ErrUsage
		}
		if packet, err = e.packetPath(p, *args.Out); err != nil {
			return "", err
		}
	}
	db, err := e.open(p, true)
	if err != nil {
		return "", err
	}
	defer db.Close()
	result, err := e.execute(db, command, args)
	if err != nil {
		return "", err
	}
	if err := db.Commit(); err != nil {
		return "", err
	}
	if command != Transfer {
		return result, nil
	}
	if err := e.writeJSON(packet, result); err != nil {
		return "", err
	}
	return quoted(*args.Out), nil
}

// RecordCommitted records a commit of the repository at repo, which need no
// longer exist, unless its clone already has it. Only the first line of
// subject is kept.
func (e *Env) RecordCommitted(at Location, repo, commit, subject string, branch *string) (string, error) {
	resolved, err := e.canonical(resolve(e.Cwd, repo))
	if err != nil {
		return "", err
	}
	if end := strings.IndexAny(subject, "\r\n"); end >= 0 {
		subject = subject[:end]
	}
	args := store.NewWorkArgs()
	args.Repo, args.Commit, args.Subject, args.Branch = &resolved, &commit, subject, branch
	return e.Work(at, RecordCommit, args)
}

// execute runs command inside the open transaction of db.
func (e *Env) execute(db *store.Ledger, command Command, args store.WorkArgs) (string, error) {
	w, err := db.Work(args)
	if err != nil {
		return "", err
	}
	if args.Item != nil {
		found, err := w.ItemExists()
		if err != nil {
			return "", err
		}
		if !found {
			return "", store.ErrUnknownWorkItem
		}
		if command != Transfer && command != Dependencies {
			departed, err := w.Departed()
			if err != nil {
				return "", err
			}
			if departed {
				return "", ErrAuthorityTransferred
			}
		}
	}
	switch command {
	case Claim, Renew, Release, Complete:
		return lease(db, w, command)
	case Transfer:
		return prepare(db, w, args)
	case Accept:
		if args.Target == nil {
			return "", ErrUsage
		}
		return e.accept(db, w, *args.Target)
	case Home:
		home, err := db.Identity()
		if err != nil {
			return "", err
		}
		return quoted(home), nil
	case Dependencies:
		return w.Dependencies()
	case Update, PartOf, BlockedBy, Attach, Attribute, Link, Event:
		if args.Item != nil {
			if err := w.Guard(); err != nil {
				return "", err
			}
		}
	}
	switch command {
	case PartOf, BlockedBy:
		return graph(w, command, args.Clear, args.ExternalHome)
	case Attach, Attribute:
		return e.attribute(db, w, command, args)
	case RecordCommit:
		// The clone, when the repository is still there to ask, comes first: a
		// commit is recorded once per clone, whatever worktree path it carries.
		if args.Repo != nil {
			if clone, err := e.cloneOf(*args.Repo); err == nil {
				if err := db.SetClone(*args.Repo, clone); err != nil {
					return "", err
				}
			}
		}
		return "null", w.RecordCommit()
	case New, Update:
		if command == Update && args.Holder != nil && args.Status != nil && *args.Status == "done" {
			return "", ErrUseComplete
		}
		return change(db, w, command, args)
	case Link:
		return "null", w.AddLink()
	case Event:
		return w.AddEvent()
	}
	return "", ErrUsage
}

func lease(db *store.Ledger, w *store.Work, command Command) (string, error) {
	if _, err := db.Identity(); err != nil {
		return "", err
	}
	if command == Claim {
		held, err := w.HeldOrDone()
		if err != nil {
			return "", err
		}
		if held {
			return "", ErrAlreadyHeldOrCompleted
		}
	} else if err := w.Guard(); err != nil {
		return "", err
	}
	return w.Lease(string(command))
}

func graph(w *store.Work, command Command, clear bool, externalHome string) (string, error) {
	if clear {
		return "null", w.ClearParent()
	}
	relation := store.BlockedBy
	if command == PartOf {
		relation = store.PartOf
	}
	if externalHome == "" {
		found, err := w.TargetExists()
		if err != nil {
			return "", err
		}
		if !found {
			return "", ErrUnknownTarget
		}
		cycle, err := w.Cycles(relation)
		if err != nil {
			return "", err
		}
		if cycle {
			return "", ErrCycle
		}
	}
	if command == PartOf {
		return "null", w.SetParent()
	}
	if err := w.AddDependency(); err != nil {
		return "", err
	}
	return w.Dependencies()
}

// change creates or updates a work item and returns its ID.
func change(db *store.Ledger, w *store.Work, command Command, args store.WorkArgs) (string, error) {
	var id string
	var err error
	if command == New {
		if id, err = w.CreateItem(); err != nil {
			return "", err
		}
	} else {
		if args.Item == nil {
			return "", ErrUsage
		}
		id = strconv.FormatInt(*args.Item, 10)
	}
	repos, err := db.MergedRefs(id, "repos", args.Repos)
	if err != nil {
		return "", err
	}
	prs, err := db.MergedRefs(id, "prs", args.PRs)
	if err != nil {
		return "", err
	}
	if err := w.UpdateItem(id, repos, prs); err != nil {
		return "", err
	}
	for _, url := range args.PRs {
		if err := w.LinkPR(id, url); err != nil {
			return "", err
		}
	}
	return id, nil
}

// recorded finds the recorded commit a reference names. A commit is found by
// its full hash wherever it was recorded: from its clone, from any worktree of
// it, and after the worktree it was made in is removed. Without a reference it
// is the latest unclaimed commit of this checkout, its clone or a worktree.
func (e *Env) recorded(db *store.Ledger, args store.WorkArgs) (string, error) {
	here := "."
	if args.Repo != nil {
		here = *args.Repo
	}
	// A removed worktree's path is kept as given, to match what was recorded.
	top, err := e.git(here, "rev-parse", "--show-toplevel")
	if err != nil {
		top = ""
		if args.Repo != nil {
			top = *args.Repo
		}
	}
	clone, err := e.cloneOf(here)
	if err != nil {
		if clone, err = db.CloneOf(top); err != nil {
			return "", err
		}
	}
	if args.Commit == nil {
		if top == "" && clone == "" {
			return "", ErrNotARepository
		}
		return db.LatestUnclaimed(top, clone)
	}
	ref, sha := *args.Commit, ""
	if top != "" {
		if sha, err = e.git(here, "rev-parse", "--quiet", "--verify", "--end-of-options", ref+"^{commit}"); err != nil {
			sha = ""
		}
	}
	// Unknown to Git here: a hash or an unambiguous prefix of one, of at least
	// seven digits.
	prefix := sha
	if prefix == "" {
		if len(ref) < 7 || len(ref) > 40 || strings.Trim(ref, "0123456789abcdefABCDEF") != "" {
			return "", ErrUnknownCommit
		}
		prefix = strings.ToLower(ref)
	}
	return db.FindCommit(top, clone, prefix, sha)
}

func (e *Env) attribute(db *store.Ledger, w *store.Work, command Command, args store.WorkArgs) (string, error) {
	event, err := e.recorded(db, args)
	if err != nil {
		return "", err
	}
	if event == "" {
		return "", ErrUnknownCommit
	}
	previous, err := w.PreviousItem(event)
	if err != nil {
		return "", err
	}
	if previous != "" {
		unavailable, err := w.Unavailable(previous)
		if err != nil {
			return "", err
		}
		if unavailable {
			return "", ErrPreviousItemUnavailable
		}
	}
	// The item names the commit's clone, not the worktree it was made in.
	repo, err := db.CommitRepo(event)
	if err != nil {
		return "", err
	}
	update := args
	update.Repos = nil
	if repo != "" {
		update.Repos = []string{repo}
	}
	if _, err := change(db, w, Update, update); err != nil {
		return "", err
	}
	return w.AttachEvent(event, string(command))
}
