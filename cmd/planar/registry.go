package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/locusipse/etcli-go"

	"github.com/locusipse/planar/internal/ledger"
)

// registryVersion is the "version" of every JSON document of a registry
// command. Members and error codes may be added without changing it.
const registryVersion = 1

// The argument structs of the registry's commands. The ledger flags are the
// root's, which these commands refuse.

type registryArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
}

func (a *registryArgs) common() *registryArgs { return a }

type whichArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Dir                         *string
}

type tellArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Id, Folder                  string
	Name                        *string
	Repo                        []string
}

type addProjectArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Id, Folder                  string
	Name                        *string
}

type updateProjectArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Id                          string
	Folder, Name                *string
}

type projectArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Id                          string
}

type setRepoArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Id, Name, Path              string
}

type forgetRepoArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Id, Name                    string
}

type linksArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Id                          string
	Requires                    []string
}

type workspaceArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Name                        string
}

type renameArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Name, To                    string
}

type putArgs struct {
	Ledger, Directory, Database *string
	Json                        bool
	Name, Id                    string
}

// isLedgerFlag reports that a word of the command line is --ledger.
func isLedgerFlag(arg string) bool { return arg == "--ledger" || strings.HasPrefix(arg, "--ledger=") }

// answer is what a registry command prints: one JSON document, or lines.
type answer struct {
	document any
	text     func(io.Writer)
}

// handle runs a registry command. It refuses a named ledger, and with --json
// prints a failure as a document too.
func handle[T any](c *cli, common func(*T) (json bool, directory, database, named *string), fn func(*T) (answer, error)) etcli.Handler {
	return etcli.Handle(func(_ context.Context, args *T) error {
		asJSON, directory, database, named := common(args)
		var result answer
		var err error
		if directory != nil || database != nil || named != nil && c.ledgerFlag {
			err = ledger.ErrLedgerNotAllowed
		} else {
			result, err = fn(args)
		}
		if err != nil {
			if asJSON {
				if written := c.json(failure(err)); written != nil {
					return written
				}
			}
			return err
		}
		if asJSON {
			return c.json(result.document)
		}
		var out strings.Builder
		result.text(&out)
		_, err = io.WriteString(c.out, out.String())
		return err
	})
}

func (c *cli) json(document any) error {
	encoder := json.NewEncoder(c.out)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(document)
}

func failure(err error) any {
	document := struct {
		Version int                `json:"version"`
		Error   string             `json:"error"`
		HeldBy  *ledger.ProjectRef `json:"held_by,omitempty"`
		Path    string             `json:"path,omitempty"`
	}{Version: registryVersion, Error: ledger.ErrorName(err)}
	var held *ledger.HeldError
	if errors.As(err, &held) {
		document.HeldBy, document.Path = &held.By, held.Path
	}
	return document
}

// safe is a name or path as text prints it: itself, or quoted with its control
// and other unprintable characters escaped.
func safe(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return s
	}
	return strconv.Quote(s)
}

// A quoting is how the text that others gave is printed beside planar's own
// words: IDs and names of projects and workspaces, names of repositories, and
// titles, paths and next steps.
type quoting struct{ name, repository, text func(string) string }

// asGiven quotes only what cannot be printed.
var asGiven = quoting{safe, safe, safe}

func (q quoting) named(id, name string) string {
	if name == "" {
		return q.name(id)
	}
	return q.name(id) + " (" + q.name(name) + ")"
}

func named(id, name string) string { return asGiven.named(id, name) }

// required is a required project: what planar says of one that is not
// registered is not quoted as a name is.
func (q quoting) required(r ledger.Requirement) string {
	if r.Name == nil {
		return q.name(r.Project) + " (unknown here)"
	}
	return q.named(r.Project, *r.Name)
}

func behind(versions *int64, resolves bool) string {
	text := "unknown versions behind"
	if versions != nil {
		text = strconv.FormatInt(*versions, 10) + " versions behind"
	}
	if !resolves {
		text += ", broken"
	}
	return text
}

func printProject(w io.Writer, p ledger.Project) { asGiven.project(w, p) }

func (q quoting) project(w io.Writer, p ledger.Project) {
	fmt.Fprintf(w, "%s\n  Folder: %s\n", q.named(p.ID, p.Name), q.text(p.Folder))
	if p.Workspace != nil {
		fmt.Fprintf(w, "  Workspace: %s\n", q.name(*p.Workspace))
	}
	for _, r := range p.Repositories {
		missing := ""
		if !r.Present {
			missing = " (missing)"
		}
		fmt.Fprintf(w, "  Repository: %s %s%s\n", q.repository(r.Name), q.text(r.Path), missing)
	}
	for _, r := range p.Requires {
		fmt.Fprintf(w, "  Requires: %s, %s\n", q.required(r), behind(r.VersionsBehind, r.Resolves))
	}
	for _, r := range p.RequiredBy {
		fmt.Fprintf(w, "  Required by: %s, %s\n", q.named(r.Project, r.Name), behind(r.VersionsBehind, r.Resolves))
	}
}

func projectAnswer(p ledger.Project, err error) (answer, error) {
	return answer{struct {
		Version int            `json:"version"`
		Project ledger.Project `json:"project"`
	}{registryVersion, p}, func(w io.Writer) { printProject(w, p) }}, err
}

func workspaceAnswer(all []ledger.Workspace, err error) (answer, error) {
	return answer{struct {
		Version    int                `json:"version"`
		Workspaces []ledger.Workspace `json:"workspaces"`
	}{registryVersion, all}, func(w io.Writer) {
		if len(all) == 0 {
			fmt.Fprintln(w, "nothing registered")
		}
		for _, workspace := range all {
			fmt.Fprintln(w, safe(workspace.Name))
			for _, p := range workspace.Projects {
				fmt.Fprintf(w, "  %s\n", named(p.ID, p.Name))
			}
		}
	}}, err
}

func (c *cli) which(a *whichArgs) (answer, error) {
	dir := ""
	if a.Dir != nil {
		dir = *a.Dir
	}
	found, err := c.env.Which(dir)
	if err != nil {
		return answer{}, err
	}
	type project struct {
		ID        string  `json:"id"`
		Name      string  `json:"name"`
		Folder    string  `json:"folder"`
		Workspace *string `json:"workspace"`
	}
	type repository struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	document := struct {
		Version    int         `json:"version"`
		Directory  string      `json:"directory"`
		Project    *project    `json:"project"`
		Repository *repository `json:"repository"`
		MovedFrom  *string     `json:"moved_from"`
	}{Version: registryVersion, Directory: found.Directory, MovedFrom: found.MovedFrom}
	if p, r := found.Project, found.Repository; p != nil {
		document.Project = &project{p.ID, p.Name, p.Folder, p.Workspace}
		document.Repository = &repository{r.Name, r.Path}
	}
	return answer{document, func(w io.Writer) {
		if found.Project == nil {
			fmt.Fprintln(w, "none")
			return
		}
		fmt.Fprintf(w, "%s\n  Folder: %s\n  Repository: %s %s\n", named(found.Project.ID, found.Project.Name),
			safe(found.Project.Folder), safe(found.Repository.Name), safe(found.Repository.Path))
		if found.MovedFrom != nil {
			fmt.Fprintf(w, "  Moved from: %s\n", safe(*found.MovedFrom))
		}
	}}, nil
}

func (c *cli) listProjects(*registryArgs) (answer, error) {
	return projectsAnswer(c.env.Projects())
}

// registryID is the registry's ID in a document, null for none.
func registryID(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// projectsAnswer is what project list prints.
func projectsAnswer(id string, projects []ledger.Project, err error) (answer, error) {
	return answer{struct {
		Version  int              `json:"version"`
		Registry *string          `json:"registry"`
		Projects []ledger.Project `json:"projects"`
	}{registryVersion, registryID(id), projects}, func(w io.Writer) {
		if len(projects) == 0 {
			fmt.Fprintln(w, "nothing registered")
		}
		for _, p := range projects {
			printProject(w, p)
		}
	}}, err
}

func (c *cli) showProject(a *projectArgs) (answer, error) {
	p, items, err := c.env.Project(a.Id)
	return answer{struct {
		Version int               `json:"version"`
		Project ledger.Project    `json:"project"`
		Items   []ledger.InFlight `json:"items"`
	}{registryVersion, p, items}, func(w io.Writer) {
		printProject(w, p)
		asGiven.work(w, items)
	}}, err
}

func (q quoting) work(w io.Writer, items []ledger.InFlight) {
	for _, item := range items {
		fmt.Fprintf(w, "  In flight: #%d [%s] %s\n    Next: %s\n", item.ID, safe(item.Status), q.text(item.Title), q.text(item.NextStep))
	}
}

// registry is the commands on the registry of projects.
func (c *cli) registry() []etcli.Cmd {
	// A leaf of the registry: cmd with its handler.
	leaf := func(h etcli.Handler, cmd etcli.Cmd) etcli.Cmd {
		cmd.Run = h
		return cmd
	}
	id := etcli.Positional{Name: "id", Desc: "The project's ID, as its teller made it"}
	workspace := etcli.Positional{Name: "name", Desc: "The workspace's name"}
	nameFlag := etcli.Flag{Long: "--name", ValueName: "NAME", Desc: "A name to show"}
	folderFlag := etcli.Flag{Long: "--folder", Required: true, ValueName: "PATH", Desc: "The project's folder"}
	project := func(a *projectArgs) (bool, *string, *string, *string) {
		return a.Json, a.Directory, a.Database, a.Ledger
	}
	workspaces := func(a *workspaceArgs) (bool, *string, *string, *string) {
		return a.Json, a.Directory, a.Database, a.Ledger
	}
	plain := func(a *registryArgs) (bool, *string, *string, *string) {
		return a.Json, a.Directory, a.Database, a.Ledger
	}
	return []etcli.Cmd{
		leaf(handle(c, plain, c.showMap), etcli.Cmd{
			Name: "map", Desc: "Show the map of projects: a terminal screen, or plain lines",
			LongDesc: "Show the map of projects: workspaces and projects, links, and work in flight. It writes nothing.\n" +
				"On a terminal it is a screen: ? shows the keys, r reads again, and o opens the selected\n" +
				"project with the forma on PATH (forma project open ID).\n" +
				"Elsewhere it prints plain lines; with --json, one document of the whole map for programs.",
		}),
		leaf(handle(c, func(a *explorerArgs) (bool, *string, *string, *string) {
			return a.Json, a.Directory, a.Database, a.Ledger
		}, c.explore), etcli.Cmd{
			Name: "explorer", Desc: "Open the web page over the map of projects",
			LongDesc: "Open the web page over the map of projects: runs the program planar-explorer until it ends,\n" +
				"with Ctrl-C, and exits with its code. The program is the one PLANAR_EXPLORER names, else\n" +
				"the explorer setting (planar config), else the one PLANAR_INSTALLED_EXPLORER names, else\n" +
				"planar-explorer beside planar, else on PATH. The page asks this planar (PLANAR_EXPLORER_PLANAR).",
			Flags: []etcli.Flag{
				{Long: "--port", ValueName: "N", Desc: "Listen on this port of 127.0.0.1"},
				{Long: "--no-open", Kind: etcli.Bool, Default: false, Desc: "Print the address and do not open a browser"},
			},
		}),
		leaf(handle(c, func(a *whichArgs) (bool, *string, *string, *string) { return a.Json, a.Directory, a.Database, a.Ledger }, c.which), etcli.Cmd{
			Name: "which", Desc: "Say which project a directory belongs to",
			Positionals: []etcli.Positional{{Name: "dir", Optional: true, Desc: "The directory (default: the current one)"}},
		}),
		{
			Name: "project", Desc: "The registry of this machine's projects",
			Cmds: []etcli.Cmd{
				leaf(handle(c, func(a *tellArgs) (bool, *string, *string, *string) { return a.Json, a.Directory, a.Database, a.Ledger },
					func(a *tellArgs) (answer, error) { return projectAnswer(c.env.Tell(a.Id, a.Folder, a.Name, a.Repo)) }), etcli.Cmd{
					Name: "tell", Desc: "Record everything known of one project, replacing its repositories",
					Flags: []etcli.Flag{folderFlag, nameFlag,
						{Long: "--repo", List: true, ValueName: "NAME[=PATH]", Desc: "A repository; without PATH, keep the path held"}},
					Positionals: []etcli.Positional{id},
				}),
				leaf(handle(c, func(a *addProjectArgs) (bool, *string, *string, *string) {
					return a.Json, a.Directory, a.Database, a.Ledger
				}, func(a *addProjectArgs) (answer, error) {
					return projectAnswer(c.env.AddProject(a.Id, a.Folder, a.Name))
				}), etcli.Cmd{
					Name: "add", Desc: "Add a project",
					Flags: []etcli.Flag{folderFlag, nameFlag}, Positionals: []etcli.Positional{id},
				}),
				leaf(handle(c, plain, c.listProjects), etcli.Cmd{Name: "list", Desc: "List the projects, what they require and what requires them"}),
				leaf(handle(c, project, c.showProject), etcli.Cmd{
					Name: "show", Desc: "Show one project and the work in flight on it", Positionals: []etcli.Positional{id},
				}),
				leaf(handle(c, func(a *updateProjectArgs) (bool, *string, *string, *string) {
					return a.Json, a.Directory, a.Database, a.Ledger
				}, func(a *updateProjectArgs) (answer, error) {
					return projectAnswer(c.env.UpdateProject(a.Id, a.Folder, a.Name))
				}), etcli.Cmd{
					Name: "update", Desc: "Correct a project's folder or name",
					Flags:       []etcli.Flag{{Long: "--folder", ValueName: "PATH", Desc: "The project's folder"}, nameFlag},
					Positionals: []etcli.Positional{id},
					FlagGroups:  []etcli.FlagGroup{{Name: "change", Mode: etcli.RequiredOne, Flags: []string{"--folder", "--name"}}},
				}),
				leaf(handle(c, project, func(a *projectArgs) (answer, error) {
					return answer{struct {
						Version   int    `json:"version"`
						Forgotten string `json:"forgotten"`
					}{registryVersion, a.Id}, func(io.Writer) {}}, c.env.ForgetProject(a.Id)
				}), etcli.Cmd{Name: "forget", Desc: "Forget a project; no file is deleted", Positionals: []etcli.Positional{id}}),
				leaf(handle(c, func(a *linksArgs) (bool, *string, *string, *string) { return a.Json, a.Directory, a.Database, a.Ledger },
					func(a *linksArgs) (answer, error) { return projectAnswer(c.env.TellLinks(a.Id, a.Requires)) }), etcli.Cmd{
					Name: "tell-links", Desc: "Replace all that a project requires; with no --requires, nothing",
					Flags: []etcli.Flag{{Long: "--requires", List: true, ValueName: "ID=BEHIND[,broken]",
						Desc: "A required project, the versions behind (or unknown), and whether it is broken"}},
					Positionals: []etcli.Positional{id},
				}),
				{
					Name: "repo", Desc: "Correct the repositories of a project",
					Cmds: []etcli.Cmd{
						leaf(handle(c, func(a *setRepoArgs) (bool, *string, *string, *string) {
							return a.Json, a.Directory, a.Database, a.Ledger
						}, func(a *setRepoArgs) (answer, error) {
							return projectAnswer(c.env.SetRepository(a.Id, a.Name, a.Path))
						}), etcli.Cmd{
							Name: "set", Desc: "Add a repository, or correct its path",
							Positionals: []etcli.Positional{id, {Name: "name", Desc: "The repository's name in the project"},
								{Name: "path", Desc: "Its path on this machine"}},
						}),
						leaf(handle(c, func(a *forgetRepoArgs) (bool, *string, *string, *string) {
							return a.Json, a.Directory, a.Database, a.Ledger
						}, func(a *forgetRepoArgs) (answer, error) {
							return projectAnswer(c.env.ForgetRepository(a.Id, a.Name))
						}), etcli.Cmd{
							Name: "forget", Desc: "Remove a repository from a project; no file is deleted",
							Positionals: []etcli.Positional{id, {Name: "name", Desc: "The repository's name in the project"}},
						}),
					},
				},
			},
		},
		{
			Name: "workspace", Desc: "Named groups of projects; a project is in at most one",
			Cmds: []etcli.Cmd{
				leaf(handle(c, plain, func(*registryArgs) (answer, error) { return workspaceAnswer(c.env.Workspaces()) }),
					etcli.Cmd{Name: "list", Desc: "List the workspaces and their projects"}),
				leaf(handle(c, workspaces, func(a *workspaceArgs) (answer, error) { return workspaceAnswer(c.env.AddWorkspace(a.Name)) }),
					etcli.Cmd{Name: "add", Desc: "Add a workspace", Positionals: []etcli.Positional{workspace}}),
				leaf(handle(c, func(a *renameArgs) (bool, *string, *string, *string) {
					return a.Json, a.Directory, a.Database, a.Ledger
				},
					func(a *renameArgs) (answer, error) { return workspaceAnswer(c.env.RenameWorkspace(a.Name, a.To)) }),
					etcli.Cmd{Name: "rename", Desc: "Rename a workspace",
						Positionals: []etcli.Positional{workspace, {Name: "to", Desc: "The new name"}}}),
				leaf(handle(c, workspaces, func(a *workspaceArgs) (answer, error) { return workspaceAnswer(c.env.RemoveWorkspace(a.Name)) }),
					etcli.Cmd{Name: "remove", Desc: "Remove a workspace; its projects stay", Positionals: []etcli.Positional{workspace}}),
				leaf(handle(c, func(a *putArgs) (bool, *string, *string, *string) { return a.Json, a.Directory, a.Database, a.Ledger },
					func(a *putArgs) (answer, error) {
						return workspaceAnswer(c.env.PutInWorkspace(a.Name, a.Id))
					}),
					etcli.Cmd{Name: "put", Desc: "Put a project in a workspace", Positionals: []etcli.Positional{workspace, id}}),
				leaf(handle(c, project, func(a *projectArgs) (answer, error) { return workspaceAnswer(c.env.PutInWorkspace("", a.Id)) }),
					etcli.Cmd{Name: "take", Desc: "Take a project out of its workspace", Positionals: []etcli.Positional{id}}),
			},
		},
	}
}
