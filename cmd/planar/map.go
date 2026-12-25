// planar map: the screen that shows the registry and the work in flight, and
// the plain lines it prints outside a terminal. It writes nothing. A project
// is opened by handing the terminal to Forma.

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/locusipse/etui-go"

	"github.com/locusipse/planar/internal/ledger"
)

// The views of the screen.
const (
	viewProjects = "projects"
	viewLinks    = "links"
	viewWork     = "work"
)

// The items that are not a workspace ("w/"), project ("p/"), link ("l/") or
// work item ("i/").
const (
	noWorkspace = "none"
	emptyItem   = "empty"
)

// howToAdd says how a project gets into an empty registry.
const howToAdd = "A program that makes a project tells Planar of it (planar project tell).\n" +
	"By hand: planar project add ID --folder PATH"

// The map quotes text that could be read as planar's own words: what starts as
// a quotation, has a run of spaces or one at an end, ends as the mark of what
// is missing, or holds a mark or a label that planar writes. A name is also held
// to the punctuation around names, and is none of the words planar writes where
// there is nothing to name.
const marks = `^"|^ | $|  | - | \(|\(missing\)$| requires |(Folder|Workspace|Repository|Requires|Required by|In flight|Project|Next): `

var inMap = quoting{
	name:       quoteOn(regexp.MustCompile(marks + `|, |: |[()]|^(unknown here|none|In no workspace)$`)),
	repository: quoteOn(regexp.MustCompile(marks + `| `)),
	text:       quoteOn(regexp.MustCompile(marks)),
}

// blanks show as a space or as nothing, and unicode counts them printable.
const blanks = "\u115f\u1160\u2800\u3164\uffa0"

// ignorable marks draw nothing by themselves, and unicode counts them printable.
// They have their use, as after an emoji, so they are no reason to quote; text
// is read without them to see whether it passes for planar's own.
const ignorable = `\x{34f}\x{17b4}\x{17b5}\x{180b}-\x{180f}\x{fe00}-\x{fe0f}\x{e0100}-\x{e01ef}`

var (
	ignored = regexp.MustCompile(`[` + ignorable + `]`)
	unseen  = regexp.MustCompile(`[` + blanks + ignorable + `]`)
)

// escapeUnseen writes each blank and ignorable mark in a quotation as its escape.
func escapeUnseen(quoted string) string {
	return unseen.ReplaceAllStringFunc(quoted, func(s string) string {
		return strings.Trim(strconv.QuoteToASCII(s), `"`)
	})
}

// quoteOn quotes text that found matches or that holds a blank. No run of spaces stays in a
// quotation, so that wrapping cannot set a part of it where a fact stands.
func quoteOn(found *regexp.Regexp) func(string) string {
	return func(s string) string {
		quoted := safe(s)
		if quoted == s {
			if !found.MatchString(ignored.ReplaceAllString(s, "")) && !strings.ContainsAny(s, blanks) {
				return s
			}
			quoted = strconv.Quote(s)
		}
		return strings.ReplaceAll(escapeUnseen(quoted), "  ", ` \x20`)
	}
}

// listNames is what the lists call each registered project: the screen cuts a
// line at its end, and an ID can fill it. The name, or the ID when there is no
// name, and both when two projects would be called alike.
func listNames(m ledger.Map) map[string]string {
	called := func(p ledger.MappedProject) string {
		if p.Name == "" {
			return inMap.name(p.ID)
		}
		return inMap.name(p.Name)
	}
	count := map[string]int{}
	for _, p := range m.Projects {
		count[called(p)]++
	}
	names := map[string]string{}
	for _, p := range m.Projects {
		names[p.ID] = called(p)
		if count[names[p.ID]] > 1 && p.Name != "" {
			names[p.ID] += " (" + inMap.name(p.ID) + ")"
		}
	}
	return names
}

func (c *cli) showMap(a *registryArgs) (answer, error) {
	m, err := c.env.Map()
	if err != nil {
		return answer{}, err
	}
	if a.Json {
		return answer{document: mapDocumentOf(m)}, nil
	}
	plain := answer{text: func(w io.Writer) { printMap(w, m) }}
	out, ok := c.stdout.(*os.File)
	if !ok {
		return plain, nil
	}
	// Ctrl-C is the screen's to take: here it would end the screen while
	// Forma has the terminal.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	source := &mapSource{load: c.env.Map, next: &m}
	err = etui.Browse(ctx, source, etui.BrowseOptions{Title: "planar map", In: os.Stdin, Out: out})
	switch {
	case errors.Is(err, etui.ErrNoTerminal):
		return plain, nil
	case err != nil && !errors.Is(err, context.Canceled):
		return answer{}, err
	}
	return answer{text: func(io.Writer) {}}, nil
}

// A mapDocument is the whole map for programs: the members of the document of
// project list, with more about each project, and the rest of the map.
type mapDocument struct {
	Version    int                 `json:"version"`
	Registry   *string             `json:"registry"`
	Projects   []mapProject        `json:"projects"`
	Workspaces []ledger.Workspace  `json:"workspaces"`
	Links      []mapLink           `json:"links"`
	Items      []ledger.MappedItem `json:"items"`
}

type mapProject struct {
	ledger.MappedProject
	State string `json:"state"`
}

// A mapLink is one requirement, with the project that has it and its state.
type mapLink struct {
	From           string  `json:"from"`
	To             string  `json:"to"`
	Name           *string `json:"name"`
	Known          bool    `json:"known"`
	VersionsBehind *int64  `json:"versions_behind"`
	Resolves       bool    `json:"resolves"`
	State          string  `json:"state"`
}

// mapDocumentOf has the states and the order of links that the screen shows.
func mapDocumentOf(m ledger.Map) mapDocument {
	d := mapDocument{Version: registryVersion, Registry: registryID(m.Registry), Projects: []mapProject{},
		Workspaces: m.Workspaces, Links: []mapLink{}, Items: m.Items}
	for _, p := range m.Projects {
		state, _ := projectState(p)
		d.Projects = append(d.Projects, mapProject{p, state})
	}
	for _, l := range links(m) {
		state, _ := l.state()
		d.Links = append(d.Links, mapLink{From: l.from.ID, To: l.to.Project, Name: l.to.Name, Known: l.to.Known,
			VersionsBehind: l.to.VersionsBehind, Resolves: l.to.Resolves, State: state})
	}
	return d
}

// A mapSource gives the screen one reading of the map. The screen asks for the
// index when it opens and at every refresh, which reads again.
type mapSource struct {
	load func() (ledger.Map, error)

	mu    sync.Mutex
	next  *ledger.Map // read already, for the first index
	m     ledger.Map
	forma string // the forma found, "" when none is
}

func (s *mapSource) Index(ctx context.Context) (etui.Index, error) {
	m, err := s.reading(ctx)
	if err != nil {
		return etui.Index{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m = m
	// One found only through a relative folder of PATH is not run.
	if s.forma, err = exec.LookPath("forma"); err != nil {
		s.forma = ""
	}
	return etui.Index{Views: []etui.View{{ID: viewProjects, Title: "Projects"}, {ID: viewLinks, Title: "Links"},
		{ID: viewWork, Title: "In flight"}}}, nil
}

// reading is the map read already, or a new reading. A database another
// command holds is waited for, and that wait does not keep the person from
// leaving: nothing is written, so an unfinished reading can be dropped.
func (s *mapSource) reading(ctx context.Context) (ledger.Map, error) {
	s.mu.Lock()
	next := s.next
	s.next = nil
	s.mu.Unlock()
	if next != nil {
		return *next, nil
	}
	type result struct {
		m   ledger.Map
		err error
	}
	done := make(chan result, 1)
	go func() {
		m, err := s.load()
		done <- result{m, err}
	}()
	select {
	case <-ctx.Done():
		return ledger.Map{}, ctx.Err()
	case r := <-done:
		if r.err != nil {
			return ledger.Map{}, inOneLine(r.err)
		}
		return r.m, nil
	}
}

// inOneLine is a failure as planar reports it, on one line.
func inOneLine(err error) error {
	var said strings.Builder
	report(&said, err)
	lines := strings.Split(strings.TrimSpace(said.String()), "\n")
	for i := range lines {
		lines[i] = strings.TrimPrefix(lines[i], "error: ")
	}
	return errors.New(strings.Join(lines, "; "))
}

func (s *mapSource) shown() (ledger.Map, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m, s.forma
}

func (s *mapSource) Items(_ context.Context, view, parent string) ([]etui.Item, error) {
	m, forma := s.shown()
	var items []etui.Item
	names := listNames(m)
	switch view {
	case viewProjects:
		return projectItems(m, forma, parent), nil
	case viewLinks:
		for _, l := range links(m) {
			status, tone := l.state()
			items = append(items, etui.Item{ID: l.id(), Title: l.line(names[l.from.ID], l.required(names)), Status: status, Tone: tone,
				Actions: []etui.Action{openAction(forma, l.from.ID)}})
		}
	case viewWork:
		for _, w := range m.Items {
			title := fmt.Sprintf("#%d %s", w.ID, inMap.text(w.Title))
			if len(w.Projects) > 0 {
				called := make([]string, len(w.Projects))
				for i, p := range w.Projects {
					called[i] = names[p.ID]
				}
				title += " - " + strings.Join(called, ", ")
			}
			item := etui.Item{ID: "i/" + strconv.FormatInt(w.ID, 10), Title: title, Status: safe(w.Status)}
			if w.Status == "blocked" {
				item.Tone = etui.Attention
			}
			// With several projects, which to open is not a guess to make.
			if len(w.Projects) == 1 {
				item.Actions = []etui.Action{openAction(forma, w.Projects[0].ID)}
			}
			items = append(items, item)
		}
	default:
		return nil, fmt.Errorf("there is no view %q", view)
	}
	return items, nil
}

// projectItems is the workspaces with their projects and the projects in none,
// which without a workspace are the top items.
func projectItems(m ledger.Map, forma, parent string) []etui.Item {
	var items []etui.Item
	if parent == "" {
		if len(m.Projects) == 0 {
			items = append(items, etui.Item{ID: emptyItem, Title: "nothing registered", Status: "empty"})
		}
		for _, w := range m.Workspaces {
			status, tone := worstState(inWorkspace(m, "w/"+w.Name), "workspace")
			items = append(items, etui.Item{ID: "w/" + w.Name, Title: fmt.Sprintf("%s (%d)", inMap.name(w.Name), len(w.Projects)),
				Status: status, Tone: tone, Branch: len(w.Projects) > 0})
		}
		if len(m.Workspaces) > 0 {
			if n := len(inWorkspace(m, noWorkspace)); n > 0 {
				status, tone := worstState(inWorkspace(m, noWorkspace), "group")
				items = append(items, etui.Item{ID: noWorkspace, Title: fmt.Sprintf("In no workspace (%d)", n),
					Status: status, Tone: tone, Branch: true})
			}
			return items
		}
		parent = noWorkspace
	}
	names := listNames(m)
	for _, p := range inWorkspace(m, parent) {
		status, tone := projectState(p)
		items = append(items, etui.Item{ID: "p/" + p.ID, Title: names[p.ID], Status: status, Tone: tone,
			Actions: []etui.Action{openAction(forma, p.ID)}})
	}
	return items
}

// inWorkspace is the projects of a workspace item, "w/NAME" or noWorkspace.
func inWorkspace(m ledger.Map, item string) []ledger.MappedProject {
	var in []ledger.MappedProject
	for _, p := range m.Projects {
		if p.Workspace == nil && item == noWorkspace || p.Workspace != nil && item == "w/"+*p.Workspace {
			in = append(in, p)
		}
	}
	return in
}

// projectState is the worst that holds of a project: something gone, a broken
// link, a link behind.
func projectState(p ledger.MappedProject) (string, etui.Tone) {
	switch {
	case !p.FolderPresent || slices.ContainsFunc(p.Repositories, func(r ledger.ProjectRepository) bool { return !r.Present }):
		return "gone", etui.Bad
	case slices.ContainsFunc(p.Requires, func(r ledger.Requirement) bool { return !r.Resolves }):
		return "broken", etui.Bad
	case slices.ContainsFunc(p.Requires, func(r ledger.Requirement) bool { return r.VersionsBehind != nil && *r.VersionsBehind > 0 }):
		return "behind", etui.Attention
	}
	return "ok", etui.Good
}

// worstState is the worst that holds of any of the projects, and otherwise
// the word given, with no tone.
func worstState(projects []ledger.MappedProject, otherwise string) (string, etui.Tone) {
	states := map[string]etui.Tone{}
	for _, p := range projects {
		status, tone := projectState(p)
		states[status] = tone
	}
	for _, status := range []string{"gone", "broken", "behind"} {
		if tone, ok := states[status]; ok {
			return status, tone
		}
	}
	return otherwise, etui.Neutral
}

// link is one requirement of one project.
type link struct {
	from ledger.MappedProject
	to   ledger.Requirement
}

// links is every link: the broken ones first, then those behind, then those
// of which that is unknown.
func links(m ledger.Map) []link {
	var all []link
	for _, p := range m.Projects {
		for _, r := range p.Requires {
			all = append(all, link{p, r})
		}
	}
	slices.SortStableFunc(all, func(a, b link) int { return a.rank() - b.rank() })
	return all
}

func (l link) rank() int {
	switch {
	case !l.to.Resolves:
		return 0
	case l.to.VersionsBehind == nil:
		return 2
	case *l.to.VersionsBehind > 0:
		return 1
	}
	return 3
}

func (l link) state() (string, etui.Tone) {
	switch l.rank() {
	case 0:
		return "broken", etui.Bad
	case 1:
		return "behind", etui.Attention
	case 2:
		return "unknown", etui.Neutral
	}
	return "current", etui.Good
}

func (l link) id() string { return "l/" + l.from.ID + "\x00" + l.to.Project }

func (l link) line(from, to string) string {
	return from + " requires " + to + ": " + behind(l.to.VersionsBehind, l.to.Resolves)
}

// full is the link with the IDs.
func (l link) full() string {
	return l.line(inMap.named(l.from.ID, l.from.Name), inMap.required(l.to))
}

// required is what the lists call the required project.
func (l link) required(names map[string]string) string {
	if name, ok := names[l.to.Project]; ok {
		return name
	}
	return inMap.name(l.to.Project) + " (unknown here)"
}

func projectNames(projects []ledger.ProjectRef) string {
	names := make([]string, len(projects))
	for i, p := range projects {
		names[i] = inMap.named(p.ID, p.Name)
	}
	return strings.Join(names, ", ")
}

func (s *mapSource) Detail(_ context.Context, view, id string) (string, error) {
	m, _ := s.shown()
	var b strings.Builder
	switch {
	case id == emptyItem:
		return howToAdd, nil
	case view == viewProjects && strings.HasPrefix(id, "p/"):
		for _, p := range m.Projects {
			if "p/"+p.ID == id {
				printMapped(&b, p)
				return b.String(), nil
			}
		}
	case view == viewProjects:
		for _, p := range inWorkspace(m, id) {
			fmt.Fprintf(&b, "  %s\n", inMap.named(p.ID, p.Name))
		}
		return b.String(), nil
	case view == viewLinks:
		for _, l := range links(m) {
			if l.id() == id {
				fmt.Fprintln(&b, l.full())
				printMapped(&b, l.from)
				return b.String(), nil
			}
		}
	case view == viewWork:
		for _, w := range m.Items {
			if "i/"+strconv.FormatInt(w.ID, 10) == id {
				printItem(&b, w)
				for _, path := range w.Repositories {
					fmt.Fprintf(&b, "    Repository: %s\n", inMap.text(path))
				}
				return b.String(), nil
			}
		}
	}
	return "", errors.New("it is no longer listed: press r")
}

// printMapped is what project show prints, and whether the folder is there.
func printMapped(w io.Writer, p ledger.MappedProject) {
	inMap.project(w, p.Project)
	if p.Workspace == nil {
		fmt.Fprintln(w, "  In no workspace")
	}
	if !p.FolderPresent {
		fmt.Fprintln(w, "  The folder is missing")
	}
	inMap.work(w, p.Work)
}

func printItem(w io.Writer, item ledger.MappedItem) {
	projects := "none"
	if len(item.Projects) > 0 {
		projects = projectNames(item.Projects)
	}
	fmt.Fprintf(w, "  #%d [%s] %s\n    Project: %s\n    Next: %s\n",
		item.ID, safe(item.Status), inMap.text(item.Title), projects, inMap.text(item.NextStep))
}

// printMap is the map as plain lines. Only headings start a line, and every
// name, title and path is printed on the line of its fact, quoted when it could
// be read as more than itself.
func printMap(w io.Writer, m ledger.Map) {
	missing := func(present bool) string {
		if present {
			return ""
		}
		return " (missing)"
	}
	projects := func(item string) {
		for _, p := range inWorkspace(m, item) {
			fmt.Fprintf(w, "  %s\n    Folder: %s%s\n", inMap.named(p.ID, p.Name), inMap.text(p.Folder), missing(p.FolderPresent))
			for _, r := range p.Repositories {
				fmt.Fprintf(w, "    Repository: %s %s%s\n", inMap.repository(r.Name), inMap.text(r.Path), missing(r.Present))
			}
		}
	}
	if len(m.Projects) == 0 {
		fmt.Fprintf(w, "nothing registered\n%s\n", howToAdd)
	}
	for _, workspace := range m.Workspaces {
		fmt.Fprintf(w, "Workspace %s\n", inMap.name(workspace.Name))
		projects("w/" + workspace.Name)
	}
	if len(inWorkspace(m, noWorkspace)) > 0 {
		fmt.Fprintln(w, "In no workspace")
		projects(noWorkspace)
	}
	if all := links(m); len(all) > 0 {
		fmt.Fprintln(w, "Links")
		for _, l := range all {
			fmt.Fprintf(w, "  %s\n", l.full())
		}
	}
	if len(m.Items) > 0 {
		fmt.Fprintln(w, "In flight")
		for _, item := range m.Items {
			printItem(w, item)
		}
	}
}

// openAction opens a project in the forma found on PATH, or says why not.
func openAction(forma, id string) etui.Action {
	const key, label = "o", "open in forma"
	var why error
	switch {
	case forma == "":
		why = errors.New("forma is not installed: there is no forma on PATH")
	case strings.HasPrefix(id, "-"):
		why = errors.New("forma would read an ID that starts with \"-\" as a flag")
	}
	if why != nil {
		return etui.Action{Key: key, Label: label, Run: func(context.Context) (string, error) { return "", why }}
	}
	return etui.Action{Key: key, Label: label, Handover: func(ctx context.Context, in, out *os.File) error {
		return runForma(ctx, forma, id, in, out)
	}}
}

// interruptArrives is long enough for a signal to reach the screen.
const interruptArrives = 200 * time.Millisecond

// runForma hands the terminal to "forma project open ID" and gives its reason
// when it fails.
func runForma(ctx context.Context, forma, id string, in, out *os.File) error {
	said := &tail{}
	command := exec.CommandContext(ctx, forma, "project", "open", id)
	command.Stdin, command.Stdout, command.Stderr = in, out, io.MultiWriter(out, said)
	command.Cancel = func() error { return command.Process.Signal(syscall.SIGTERM) }
	command.WaitDelay = 5 * time.Second
	err := startAsCalled(command)
	if err == nil {
		err = command.Wait()
		// Ctrl-C reaches planar as it does forma. The screen drops it only
		// while forma has the terminal, and hears of it a moment later.
		time.Sleep(interruptArrives)
	}
	var exit *exec.ExitError
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	if errors.As(err, &exit) {
		// Ctrl-C is how a program that serves is left.
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() && status.Signal() == syscall.SIGINT {
			return nil
		}
	}
	if reason := said.reason(); reason != "" {
		return errors.New(reason)
	}
	return err
}

// startAsCalled starts a program with the umask planar was started with:
// planar's own keeps its files private.
func startAsCalled(command *exec.Cmd) error {
	if startUmask >= 0 {
		defer syscall.Umask(syscall.Umask(startUmask))
	}
	return command.Start()
}

// tail keeps the end of what a program wrote to standard error.
type tail struct{ text []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.text = append(t.text, p...)
	t.text = t.text[max(len(t.text)-4096, 0):]
	return len(p), nil
}

// reason is the last line forma signed, else the last line.
func (t *tail) reason() string {
	lines := strings.Split(strings.TrimSpace(string(t.text)), "\n")
	for _, line := range slices.Backward(lines) {
		if strings.HasPrefix(line, "forma: ") {
			return line
		}
	}
	return lines[len(lines)-1]
}
