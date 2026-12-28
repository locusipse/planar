package main

import (
	"context"
	"io"
	"math"
	"os"
	"strconv"

	"github.com/locusipse/etcli-go"

	"github.com/locusipse/planar/internal/jsontext"
	"github.com/locusipse/planar/internal/ledger"
	"github.com/locusipse/planar/internal/store"
	"github.com/locusipse/planar/internal/view"
)

// cli is what the handlers of one run take from the process.
type cli struct {
	env *ledger.Env
	out io.Writer
	// stdout is where out writes, for the screen of map.
	stdout io.Writer
	// ledgerFlag reports that the command line itself has --ledger, which
	// PLANAR_LEDGER does not set.
	ledgerFlag bool
}

// The argument structs. Each names the root's flags itself, since a handler's
// struct has one field per flag visible at its command.

type plainArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
}

func (a *plainArgs) at() ledger.Location {
	return ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}
}

type orientArgs struct {
	Ledger, Directory, Database *string
	Json, Offline, NoScan       bool
	Events                      int64
}

type listArgs struct {
	Ledger, Directory, Database *string
	Json, All                   bool
}

type historyArgs struct {
	Ledger, Directory, Database *string
	Json, Unattached            bool
	Item                        *int64
	Search                      *string
}

type newArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Title, Next                 string
	Status                      *string
	Repo, Pr                    []string
}

type updateArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item                        int64
	Title, Next, Status, Holder *string
	Repo, Pr                    []string
	Generation                  *int64
}

type linkArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item                        int64
	Target, Kind                string
	Holder                      *string
	Generation                  *int64
}

type eventArgs struct {
	Ledger, Directory, Database  *string
	Json                         bool
	Summary, Actor               string
	Item, Generation             *int64
	Repo, Branch, Commit, Holder *string
}

type claimArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item, Seconds               int64
	Holder                      string
}

type renewArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item, Generation, Seconds   int64
	Holder                      string
	Note                        *string
}

// endArgs are the arguments of release and complete.
type endArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item, Generation            int64
	Holder                      string
	Note                        *string
}

type itemArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item                        int64
}

type blockedByArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item, Target                int64
	Home                        string
	Holder                      *string
	Generation                  *int64
}

type partOfArgs struct {
	Ledger, Directory, Database *string
	Json, Clear                 bool
	Item                        int64
	Parent, Generation          *int64
	Home                        string
	Holder                      *string
}

type recordArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Repo, Commit, Subject       string
	Branch                      *string
}

type attachArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item                        int64
	Commit                      string
	Repo, Holder                *string
	Generation                  *int64
}

type attributeArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item                        int64
	Actor                       string
	Commit, Repo, Next, Holder  *string
	Generation                  *int64
}

type transferArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Item                        int64
	To, Out                     string
	Holder                      *string
	Generation                  *int64
}

type fileArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	File                        string
}

type restoreArgs struct {
	Ledger, Directory, Database *string
	Json, PreviousHomeOffline   bool
	File                        string
}

type exportArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Out                         *string
}

type pathArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Path                        string
}

type syncArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Repo                        *string
}

type factSetArgs struct {
	Ledger, Directory, Database *string
	Json, Observed              bool
	Key, Value, Source          string
}

type factUnsetArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Key, Source                 string
}

type factsArgs struct {
	Ledger, Directory, Database *string
	Json, Drift                 bool
	Key                         *string
}

type hooksArgs struct {
	Ledger, Directory, Database *string
	Json, DryRun                bool
	Repo                        string
}

// leaf is a command that runs fn on a ledger. It names its ledger with at most
// one of the three flags, and with none uses the one in Planar's home; a group
// on the root is not checked for its leaves, so each gets it here.
func leaf[T any](fn func(*T) error, cmd etcli.Cmd) etcli.Cmd {
	cmd.FlagGroups = append(cmd.FlagGroups, etcli.FlagGroup{
		Name: "ledger", Mode: etcli.MutuallyExclusive, Flags: []string{"--ledger", "--directory", "--database"},
	})
	cmd.Run = etcli.Handle(func(_ context.Context, args *T) error { return fn(args) })
	return cmd
}

var (
	statuses       = []string{"active", "blocked", "done"}
	holderFlag     = etcli.Flag{Long: "--holder", ValueName: "NAME", Desc: "The claim's holder, when the item is claimed"}
	generationFlag = etcli.Flag{Long: "--generation", Kind: etcli.Int, ValueName: "N", Desc: "The claim's generation, when the item is claimed"}

	leaseHolder     = etcli.Flag{Long: "--holder", Required: true, ValueName: "NAME", Desc: "Who holds the claim"}
	leaseGeneration = etcli.Flag{Long: "--generation", Kind: etcli.Int, Required: true, ValueName: "N", Desc: "The claim's generation, as claim printed it"}
	leaseSeconds    = etcli.Flag{Long: "--seconds", Kind: etcli.Int, Default: int64(900), ValueName: "N", Desc: "How long the claim lasts, 1 to 31536000"}
	leaseNote       = etcli.Flag{Long: "--note", ValueName: "TEXT", Desc: "A note, which also becomes the next step"}

	itemPositional = etcli.Positional{Name: "item", Kind: etcli.Int, Desc: "The work item's ID"}
)

// flags is own followed by the two flags of a verb that changes a claimed item.
func flags(own ...etcli.Flag) []etcli.Flag { return append(own, holderFlag, generationFlag) }

func boolFlag(long, desc string) etcli.Flag {
	return etcli.Flag{Long: long, Kind: etcli.Bool, Default: false, Desc: desc}
}

func eventCount(text string) string {
	// A plus sign, and -0, are whole numbers too.
	if n, err := strconv.ParseInt(text, 10, 64); err != nil || n < 0 || n > math.MaxUint32 {
		return "expected a whole number from 0 to 4294967295"
	}
	return ""
}

// root is the command tree.
func (c *cli) root() etcli.Cmd {
	return etcli.Cmd{
		Name: "planar",
		Desc: "A work ledger: what is in flight, who holds it, and what happened",
		LongDesc: "A work ledger: what is in flight, who holds it, and what happened.\n" +
			"With no ledger named, the ledger is ledger.db in Planar's home: PLANAR_HOME, or ~/.planar.\n" +
			"The home also holds this machine's registry of projects (which, project, workspace).",
		Flags: []etcli.Flag{
			{Long: "--ledger", Kind: etcli.Path, ValueName: "PATH", Env: "PLANAR_LEDGER", Desc: "The ledger's directory or database file, whichever PATH is"},
			{Long: "--directory", Kind: etcli.Path, ValueName: "DIR", Desc: "The ledger's directory, holding ledger.db"},
			{Long: "--database", Kind: etcli.Path, ValueName: "FILE", Desc: "The ledger's database file"},
			boolFlag("--json", "Print results as JSON"),
		},
		Cmds: append(c.registry(), []etcli.Cmd{
			c.config(),
			leaf(c.orient, etcli.Cmd{
				Name: "orient", Desc: "Show local work, problems and recent history",
				Flags: []etcli.Flag{
					boolFlag("--offline", "Do not ask GitHub for the state of pull requests"),
					boolFlag("--no-scan", "Do not scan the tracked repositories; for a caller that has just run sync"),
					{Long: "--events", Kind: etcli.Int, Default: int64(10), ValueName: "N", Validator: eventCount, Desc: "How many recent events to show"},
				},
			}),
			leaf(c.list, etcli.Cmd{
				Name: "list", Desc: "List work items that are not done",
				Flags: []etcli.Flag{boolFlag("--all", "Include done and transferred items")},
			}),
			leaf(c.history, etcli.Cmd{
				Name: "history", Desc: "Show work items and their events",
				Flags: []etcli.Flag{
					{Long: "--item", Kind: etcli.Int, ValueName: "ID", Desc: "Only this work item and its events"},
					boolFlag("--unattached", "Only events attached to no work item"),
					{Long: "--search", ValueName: "TEXT", Desc: "Only records that contain TEXT, ignoring case"},
				},
				FlagGroups: []etcli.FlagGroup{{Name: "scope", Mode: etcli.MutuallyExclusive, Flags: []string{"--item", "--unattached"}}},
			}),
			leaf(c.create, etcli.Cmd{
				Name: "new", Desc: "Create a work item",
				Flags: []etcli.Flag{
					{Long: "--next", Required: true, ValueName: "STEP", Desc: "The next step"},
					{Long: "--status", Kind: etcli.Choice, Choices: statuses, Desc: "Its status (default active)"},
					{Long: "--repo", Kind: etcli.Path, List: true, ValueName: "PATH", Desc: "A repository it touches; repeat for more"},
					{Long: "--pr", List: true, ValueName: "URL", Desc: "A pull request; repeat for more"},
				},
				Positionals: []etcli.Positional{{Name: "title", Desc: "The work item's title"}},
			}),
			leaf(c.update, etcli.Cmd{
				Name: "update", Desc: "Change a work item",
				Flags: flags(
					etcli.Flag{Long: "--title", ValueName: "TITLE", Desc: "A new title"},
					etcli.Flag{Long: "--next", ValueName: "STEP", Desc: "A new next step"},
					etcli.Flag{Long: "--status", Kind: etcli.Choice, Choices: statuses, Desc: "A new status; done with a claim needs complete"},
					etcli.Flag{Long: "--repo", Kind: etcli.Path, List: true, ValueName: "PATH", Desc: "Add a repository; repeat for more"},
					etcli.Flag{Long: "--pr", List: true, ValueName: "URL", Desc: "Add a pull request; repeat for more"},
				),
				Positionals: []etcli.Positional{itemPositional},
			}),
			leaf(c.link, etcli.Cmd{
				Name: "link", Desc: "Link a document, pull request or other target to a work item",
				Flags: flags(etcli.Flag{Long: "--kind", Kind: etcli.Choice, Choices: []string{"adr", "doc", "inbox", "pr", "other"}, Default: "other", Desc: "What the target is"}),
				Positionals: []etcli.Positional{
					itemPositional,
					{Name: "target", Desc: "A URL or path"},
				},
			}),
			leaf(c.event, etcli.Cmd{
				Name: "event", Desc: "Record an event",
				Flags: flags(
					etcli.Flag{Long: "--item", Kind: etcli.Int, ValueName: "ID", Desc: "The work item it belongs to"},
					etcli.Flag{Long: "--repo", Kind: etcli.Path, ValueName: "PATH", Desc: "The repository of the commit"},
					etcli.Flag{Long: "--branch", ValueName: "NAME", Desc: "The branch"},
					etcli.Flag{Long: "--commit", ValueName: "REF", Desc: "A commit to attach"},
					etcli.Flag{Long: "--actor", Default: "human", ValueName: "NAME", Desc: "Who did it"},
				),
				Positionals: []etcli.Positional{{Name: "summary", Desc: "What happened"}},
			}),
			leaf(c.home, etcli.Cmd{Name: "home", Desc: "Print this ledger's home identity"}),
			leaf(c.claim, etcli.Cmd{
				Name: "claim", Desc: "Claim a work item for a while",
				Flags:       []etcli.Flag{leaseHolder, leaseSeconds},
				Positionals: []etcli.Positional{itemPositional},
			}),
			leaf(c.renew, etcli.Cmd{
				Name: "renew", Desc: "Extend a claim",
				Flags:       []etcli.Flag{leaseHolder, leaseGeneration, leaseSeconds, leaseNote},
				Positionals: []etcli.Positional{itemPositional},
			}),
			leaf(c.end(ledger.Release), etcli.Cmd{
				Name: "release", Desc: "Give up a claim",
				Flags:       []etcli.Flag{leaseHolder, leaseGeneration, leaseNote},
				Positionals: []etcli.Positional{itemPositional},
			}),
			leaf(c.end(ledger.Complete), etcli.Cmd{
				Name: "complete", Desc: "Finish a claimed work item",
				Flags:       []etcli.Flag{leaseHolder, leaseGeneration, leaseNote},
				Positionals: []etcli.Positional{itemPositional},
			}),
			leaf(c.dependencies, etcli.Cmd{
				Name: "dependencies", Desc: "Show what a work item is part of and waits on",
				Positionals: []etcli.Positional{itemPositional},
			}),
			leaf(c.blockedBy, etcli.Cmd{
				Name: "blocked-by", Desc: "Record that a work item waits on another",
				Flags: flags(etcli.Flag{Long: "--home", Default: "", ValueName: "HOME", Desc: "The other item's home, when it is another ledger"}),
				Positionals: []etcli.Positional{
					{Name: "item", Kind: etcli.Int, Desc: "The waiting work item"},
					{Name: "target", Kind: etcli.Int, Desc: "The work item it waits on"},
				},
			}),
			leaf(c.partOf, etcli.Cmd{
				Name: "part-of", Desc: "Make a work item part of another, or clear it",
				Flags: flags(
					etcli.Flag{Long: "--parent", Kind: etcli.Int, ValueName: "ID", Desc: "The parent work item"},
					boolFlag("--clear", "Remove the parent"),
					etcli.Flag{Long: "--home", Default: "", ValueName: "HOME", Desc: "The parent's home, when it is another ledger"},
				),
				Positionals: []etcli.Positional{itemPositional},
				FlagGroups:  []etcli.FlagGroup{{Name: "parent", Mode: etcli.RequiredExactlyOne, Flags: []string{"--parent", "--clear"}}},
			}),
			leaf(c.recordCommit, etcli.Cmd{
				Name: "record-commit", Desc: "Record a commit as an unclaimed event",
				Flags: []etcli.Flag{
					{Long: "--repo", Kind: etcli.Path, Required: true, ValueName: "PATH", Desc: "The repository"},
					{Long: "--commit", Required: true, ValueName: "SHA", Desc: "The full commit hash"},
					{Long: "--subject", Default: "", ValueName: "TEXT", Desc: "The subject; only its first line is kept"},
					{Long: "--branch", ValueName: "NAME", Desc: "The branch"},
				},
			}),
			leaf(c.attach, etcli.Cmd{
				Name: "attach", Desc: "Attach a commit to a work item",
				Flags: flags(etcli.Flag{Long: "--repo", Kind: etcli.Path, ValueName: "PATH", Desc: "The commit's repository (default: the current one)"}),
				Positionals: []etcli.Positional{
					itemPositional,
					{Name: "commit", Desc: "A commit reference"},
				},
			}),
			leaf(c.attribute, etcli.Cmd{
				Name: "attribute", Desc: "Attribute a commit and attach it to a work item",
				Flags: flags(
					etcli.Flag{Long: "--repo", Kind: etcli.Path, ValueName: "PATH", Desc: "The commit's repository (default: the current one)"},
					etcli.Flag{Long: "--actor", Required: true, ValueName: "NAME", Desc: "Who made the commit"},
					etcli.Flag{Long: "--next", ValueName: "STEP", Desc: "The work item's next step"},
				),
				Positionals: []etcli.Positional{
					itemPositional,
					{Name: "commit", Optional: true, Desc: "A commit reference (default: HEAD)"},
				},
			}),
			leaf(c.transfer, etcli.Cmd{
				Name: "transfer", Desc: "Write a packet that hands a work item to another home",
				Flags: flags(
					etcli.Flag{Long: "--to", Required: true, ValueName: "HOME", Desc: "The receiving home"},
					etcli.Flag{Long: "--out", Kind: etcli.Path, Required: true, ValueName: "FILE", Desc: "Where to write the packet, outside this ledger"},
				),
				Positionals: []etcli.Positional{itemPositional},
			}),
			leaf(c.accept, etcli.Cmd{
				Name: "accept", Desc: "Accept a transfer packet",
				Positionals: []etcli.Positional{{Name: "file", Kind: etcli.Path, Desc: "The packet"}},
			}),
			leaf(c.export, etcli.Cmd{
				Name: "export", Desc: "Write the ledger to a JSON file and print its path",
				Flags: []etcli.Flag{{Long: "--out", Kind: etcli.Path, ValueName: "FILE", Desc: "Where to write it (default: export-<time>.json in the ledger's directory)"}},
			}),
			{
				Name: "migrate", Desc: "Apply or revert schema migrations",
				Cmds: []etcli.Cmd{
					leaf(c.migrate(false), etcli.Cmd{Name: "up", Desc: "Apply every pending migration"}),
					leaf(c.migrate(true), etcli.Cmd{Name: "down", Desc: "Revert the latest migration"}),
				},
			},
			leaf(c.load, etcli.Cmd{
				Name: "import", Desc: "Load an export into an empty ledger",
				Positionals: []etcli.Positional{{Name: "file", Kind: etcli.Path, Desc: "The export to load"}},
			}),
			leaf(c.restore, etcli.Cmd{
				Name: "restore", Desc: "Restore an export as this ledger's new home",
				Flags:       []etcli.Flag{boolFlag("--previous-home-offline", "State that the previous home will not be used again")},
				Positionals: []etcli.Positional{{Name: "file", Kind: etcli.Path, Desc: "The export to restore"}},
				FlagGroups:  []etcli.FlagGroup{{Name: "confirm", Mode: etcli.RequiredExactlyOne, Flags: []string{"--previous-home-offline"}}},
			}),
			{
				Name: "repo", Desc: "Choose the repositories whose commits the ledger scans",
				Cmds: []etcli.Cmd{
					leaf(c.repoChange(c.env.RepoAdd), etcli.Cmd{
						Name: "add", Desc: "Scan a repository for commits at every orient and sync",
						Positionals: []etcli.Positional{{Name: "path", Kind: etcli.Path, Desc: "Any checkout of the repository; the ledger keeps its clone"}},
					}),
					leaf(c.repoChange(c.env.RepoRemove), etcli.Cmd{
						Name: "remove", Desc: "Stop scanning a repository; its recorded commits stay",
						Positionals: []etcli.Positional{{Name: "path", Kind: etcli.Path, Desc: "Any checkout of the repository, or the clone's path once it is gone"}},
					}),
					leaf(c.repoList, etcli.Cmd{Name: "list", Desc: "List the repositories the ledger scans"}),
				},
			},
			leaf(c.sync, etcli.Cmd{
				Name: "sync", Desc: "Scan the tracked repositories and record their new commits",
				Flags: []etcli.Flag{{Long: "--repo", Kind: etcli.Path, ValueName: "PATH", Desc: "Scan only the clone of this repository"}},
			}),
			{
				Name: "fact", Desc: "Record or remove what a source says about a key",
				Cmds: []etcli.Cmd{
					leaf(c.factSet, etcli.Cmd{
						Name: "set", Desc: "Record what a source says about a key, replacing its earlier value",
						Flags: []etcli.Flag{
							{Long: "--source", Required: true, ValueName: "NAME", Desc: "Where the value comes from"},
							boolFlag("--observed", "The source observes the thing itself; without it the source declares the value"),
						},
						Positionals: []etcli.Positional{
							{Name: "key", Desc: "What the fact is about, such as repo/example/visibility"},
							{Name: "value", Desc: "What the source says"},
						},
					}),
					leaf(c.factUnset, etcli.Cmd{
						Name: "unset", Desc: "Remove what a source says about a key",
						Flags:       []etcli.Flag{{Long: "--source", Required: true, ValueName: "NAME", Desc: "Whose value to remove"}},
						Positionals: []etcli.Positional{{Name: "key", Desc: "What the fact is about"}},
					}),
				},
			},
			leaf(c.facts, etcli.Cmd{
				Name: "facts", Desc: "List facts, each with what every source says of it",
				Flags:       []etcli.Flag{boolFlag("--drift", "Only the keys whose sources do not all give the same value")},
				Positionals: []etcli.Positional{{Name: "key", Optional: true, Desc: "Only this key"}},
			}),
			leaf(c.setupHooks, etcli.Cmd{
				Name: "setup-hooks", Desc: "Install the commit-capture Git hooks in a repository",
				Flags: []etcli.Flag{
					{Long: "--repo", Kind: etcli.Path, Required: true, ValueName: "PATH", Desc: "The repository"},
					boolFlag("--dry-run", "Say what would change and change nothing"),
				},
			}),
			leaf(c.captureHead, etcli.Cmd{Name: "capture-head", Desc: "Publish a commit receipt from Git"}),
		}...),
	}
}

// document prints a document a query built.
func (c *cli) document(asJSON bool, document jsontext.Value, err error) error {
	if err != nil {
		return err
	}
	return view.Document(c.out, asJSON, document)
}

// path prints the path a command returned.
func (c *cli) path(asJSON bool, path string, err error) error {
	if err != nil {
		return err
	}
	return view.Path(c.out, asJSON, path)
}

// result prints the result of a work command.
func (c *cli) result(asJSON bool, result string, err error) error {
	if err != nil {
		return err
	}
	return view.Result(c.out, asJSON, result)
}

// done prints the null of a command that returns nothing.
func (c *cli) done(asJSON bool, err error) error { return c.result(asJSON, "null", err) }

func (c *cli) work(at ledger.Location, asJSON bool, command ledger.Command, args store.WorkArgs) error {
	result, err := c.env.Work(at, command, args)
	return c.result(asJSON, result, err)
}

func (c *cli) orient(a *orientArgs) error {
	d, err := c.env.Orient(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger},
		ledger.OrientOptions{Offline: a.Offline, NoScan: a.NoScan, Events: uint32(a.Events)})
	return c.document(a.Json, d, err)
}

func (c *cli) list(a *listArgs) error {
	d, err := c.env.List(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.All)
	return c.document(a.Json, d, err)
}

func (c *cli) history(a *historyArgs) error {
	search := ""
	if a.Search != nil {
		search = *a.Search
	}
	d, err := c.env.History(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Item, a.Unattached, search)
	return c.document(a.Json, d, err)
}

func (c *cli) create(a *newArgs) error {
	w := store.NewWorkArgs()
	w.Title, w.Next, w.Status, w.Repos, w.PRs = &a.Title, &a.Next, a.Status, a.Repo, a.Pr
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.New, w)
}

func (c *cli) update(a *updateArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.Title, w.Next, w.Status, w.Repos, w.PRs = &a.Item, a.Title, a.Next, a.Status, a.Repo, a.Pr
	w.Holder, w.Generation = a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Update, w)
}

func (c *cli) link(a *linkArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.Target, w.Kind, w.Holder, w.Generation = &a.Item, &a.Target, a.Kind, a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Link, w)
}

func (c *cli) event(a *eventArgs) error {
	w := store.NewWorkArgs()
	w.Summary, w.Actor, w.Item, w.Repo, w.Branch, w.Commit = &a.Summary, a.Actor, a.Item, a.Repo, a.Branch, a.Commit
	w.Holder, w.Generation = a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Event, w)
}

func (c *cli) home(a *plainArgs) error {
	return c.work(a.at(), a.Json, ledger.Home, store.NewWorkArgs())
}

func (c *cli) claim(a *claimArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.Holder, w.Seconds = &a.Item, &a.Holder, a.Seconds
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Claim, w)
}

func (c *cli) renew(a *renewArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.Holder, w.Generation, w.Seconds, w.Note = &a.Item, &a.Holder, &a.Generation, a.Seconds, a.Note
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Renew, w)
}

func (c *cli) end(command ledger.Command) func(*endArgs) error {
	return func(a *endArgs) error {
		w := store.NewWorkArgs()
		w.Item, w.Holder, w.Generation, w.Note = &a.Item, &a.Holder, &a.Generation, a.Note
		return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, command, w)
	}
}

func (c *cli) dependencies(a *itemArgs) error {
	w := store.NewWorkArgs()
	w.Item = &a.Item
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Dependencies, w)
}

func (c *cli) blockedBy(a *blockedByArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.TargetID, w.ExternalHome, w.Holder, w.Generation = &a.Item, &a.Target, a.Home, a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.BlockedBy, w)
}

func (c *cli) partOf(a *partOfArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.TargetID, w.Clear, w.ExternalHome, w.Holder, w.Generation = &a.Item, a.Parent, a.Clear, a.Home, a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.PartOf, w)
}

func (c *cli) recordCommit(a *recordArgs) error {
	result, err := c.env.RecordCommitted(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger},
		a.Repo, a.Commit, a.Subject, a.Branch)
	return c.result(a.Json, result, err)
}

func (c *cli) attach(a *attachArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.Commit, w.Repo, w.Holder, w.Generation = &a.Item, &a.Commit, a.Repo, a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Attach, w)
}

func (c *cli) attribute(a *attributeArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.Commit, w.Repo, w.Actor, w.Next = &a.Item, a.Commit, a.Repo, a.Actor, a.Next
	w.Holder, w.Generation = a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Attribute, w)
}

func (c *cli) transfer(a *transferArgs) error {
	w := store.NewWorkArgs()
	w.Item, w.To, w.Out, w.Holder, w.Generation = &a.Item, &a.To, &a.Out, a.Holder, a.Generation
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Transfer, w)
}

func (c *cli) accept(a *fileArgs) error {
	w := store.NewWorkArgs()
	w.Target = &a.File
	return c.work(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Json, ledger.Accept, w)
}

func (c *cli) export(a *exportArgs) error {
	path, err := c.env.Export(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Out)
	return c.path(a.Json, path, err)
}

func (c *cli) migrate(down bool) func(*plainArgs) error {
	return func(a *plainArgs) error { return c.env.Migrate(a.at(), down) }
}

// load is import: it prints null with --json, else nothing.
func (c *cli) load(a *fileArgs) error {
	return c.done(a.Json, c.env.Load(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.File, false))
}

func (c *cli) restore(a *restoreArgs) error {
	return c.done(a.Json, c.env.Load(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.File, true))
}

func (c *cli) repoChange(change func(ledger.Location, string) (string, error)) func(*pathArgs) error {
	return func(a *pathArgs) error {
		clone, err := change(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Path)
		return c.path(a.Json, clone, err)
	}
}

func (c *cli) repoList(a *plainArgs) error {
	d, err := c.env.RepoList(a.at())
	return c.document(a.Json, d, err)
}

func (c *cli) sync(a *syncArgs) error {
	d, err := c.env.Sync(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Repo)
	return c.document(a.Json, d, err)
}

func (c *cli) factSet(a *factSetArgs) error {
	return c.done(a.Json, c.env.FactSet(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger},
		a.Key, a.Value, a.Source, a.Observed))
}

func (c *cli) factUnset(a *factUnsetArgs) error {
	return c.done(a.Json, c.env.FactUnset(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Key, a.Source))
}

func (c *cli) facts(a *factsArgs) error {
	key := ""
	if a.Key != nil {
		key = *a.Key
	}
	d, err := c.env.Facts(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, key, a.Drift)
	return c.document(a.Json, d, err)
}

func (c *cli) setupHooks(a *hooksArgs) error {
	// The hook names the file itself, not a link to it; SetupHooks resolves it.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	line, err := c.env.SetupHooks(ledger.Location{Directory: a.Directory, Database: a.Database, Ledger: a.Ledger}, a.Repo, exe, a.DryRun)
	if err != nil {
		return err
	}
	_, err = io.WriteString(c.out, line+"\n")
	return err
}

func (c *cli) captureHead(a *plainArgs) error { return c.env.CaptureHead(a.at()) }
