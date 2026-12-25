package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/locusipse/etui-go"

	"github.com/locusipse/planar/internal/ledger"
)

// mapHome is a home of its own, and the source of its map without a terminal.
type mapHome struct {
	t    *testing.T
	root string
	env  map[string]string
	s    *mapSource
}

func newMapHome(t *testing.T) *mapHome {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"PLANAR_HOME": filepath.Join(root, "home")}
	lookup := func(name string) (string, bool) { v, ok := env[name]; return v, ok }
	read := &ledger.Env{Cwd: root, Lookup: lookup}
	return &mapHome{t, root, env, &mapSource{load: read.Map}}
}

func (h *mapHome) run(args ...string) string {
	h.t.Helper()
	code, out, errs := one(h.env, args...)
	if code != 0 {
		h.t.Fatalf("%v: %d %q", args, code, errs)
	}
	return out
}

func (h *mapHome) dir(name string) string {
	h.t.Helper()
	path := filepath.Join(h.root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return path
}

func (h *mapHome) index() {
	h.t.Helper()
	if _, err := h.s.Index(context.Background()); err != nil {
		h.t.Fatal(err)
	}
}

func (h *mapHome) items(view, parent string) []etui.Item {
	h.t.Helper()
	items, err := h.s.Items(context.Background(), view, parent)
	if err != nil {
		h.t.Fatal(err)
	}
	return items
}

func (h *mapHome) detail(view, id string) string {
	h.t.Helper()
	text, err := h.s.Detail(context.Background(), view, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return text
}

// files is every file under the root with its content.
func (h *mapHome) files() map[string]string {
	h.t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(h.root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			all[path] = ""
			return err
		}
		data, err := os.ReadFile(path)
		all[path] = string(data)
		return err
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return all
}

func titles(items []etui.Item) string {
	var lines []string
	for _, item := range items {
		lines = append(lines, "["+item.Status+"] "+item.Title)
	}
	return strings.Join(lines, "\n")
}

func wants(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestMapOfAnEmptyHome(t *testing.T) {
	h := newMapHome(t)
	h.index()
	wants(t, titles(h.items(viewProjects, "")), "[empty] nothing registered")
	wants(t, h.detail(viewProjects, emptyItem), howToAdd)
	if len(h.items(viewLinks, ""))+len(h.items(viewWork, "")) != 0 {
		t.Error("an empty home has links or work")
	}
	wants(t, h.run("map"), "nothing registered\n"+howToAdd+"\n")
	wants(t, h.run("map", "--json"), "{\"version\":1,\"registry\":null,\"projects\":[],\"workspaces\":[],\"links\":[],\"items\":[]}\n")
	if _, err := os.Stat(h.env["PLANAR_HOME"]); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the home was made: %v", err)
	}
}

func TestMap(t *testing.T) {
	h := newMapHome(t)
	app, lib, folder := h.dir("app"), h.dir("lib"), h.dir("one")
	h.run("project", "tell", "p1", "--folder", folder, "--name", "One", "--repo", "app="+app)
	h.run("project", "tell", "p2", "--folder", h.dir("two"), "--repo", "lib="+lib)
	h.run("project", "tell", "p3", "--folder", h.dir("three"))
	h.run("project", "tell-links", "p1", "--requires", "p2=2", "--requires", "p3=0")
	h.run("project", "tell-links", "p2", "--requires", "p3=unknown", "--requires", "away=0,broken")
	h.run("workspace", "add", "games")
	h.run("workspace", "add", "idle")
	h.run("workspace", "put", "games", "p1")
	h.run("new", "Write", "--next", "start", "--repo", app)
	h.run("new", "Both", "--next", "wait", "--status", "blocked", "--repo", app, "--repo", lib)
	h.run("new", "Finished", "--next", "no", "--status", "done", "--repo", app)
	h.run("new", "Loose", "--next", "any")
	if err := os.Remove(lib); err != nil {
		t.Fatal(err)
	}
	before := h.files()
	h.index()

	wants(t, titles(h.items(viewProjects, "")), "[behind] games (1)\n[workspace] idle (0)\n[gone] In no workspace (2)")
	wants(t, titles(h.items(viewProjects, "w/games")), "[behind] One")
	wants(t, titles(h.items(viewProjects, noWorkspace)), "[gone] p2\n[ok] p3")
	wants(t, titles(h.items(viewLinks, "")), "[broken] p2 requires away (unknown here): 0 versions behind, broken\n"+
		"[behind] One requires p2: 2 versions behind\n"+
		"[unknown] p2 requires p3: unknown versions behind\n"+
		"[current] One requires p3: 0 versions behind")
	wants(t, titles(h.items(viewWork, "")), "[active] #1 Write - One\n[blocked] #2 Both - One, p2\n[active] #4 Loose")
	if len(h.items(viewWork, "")[0].Actions) != 1 || len(h.items(viewWork, "")[1].Actions) != 0 {
		t.Error("an item opens a project only when it names one")
	}
	wants(t, h.detail(viewProjects, "p/p2"), "p2\n  Folder: "+h.root+"/two\n  Repository: lib "+lib+" (missing)\n"+
		"  Requires: away (unknown here), 0 versions behind, broken\n  Requires: p3, unknown versions behind\n"+
		"  Required by: p1 (One), 2 versions behind\n  In no workspace\n  In flight: #2 [blocked] Both\n    Next: wait\n")
	if got := h.detail(viewWork, "i/4"); !strings.Contains(got, "Project: none") {
		t.Error(got)
	}
	for _, view := range []string{viewLinks, viewWork} {
		for _, item := range h.items(view, "") {
			h.detail(view, item.ID)
		}
	}

	// The facts are those of project show.
	for _, p := range h.s.m.Projects {
		var shown struct {
			Project ledger.Project    `json:"project"`
			Items   []ledger.InFlight `json:"items"`
		}
		if err := json.Unmarshal([]byte(h.run("project", "show", p.ID, "--json")), &shown); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(shown.Project, p.Project) || !reflect.DeepEqual(shown.Items, p.Work) {
			t.Errorf("%s:\n%+v\n%+v", p.ID, shown, p)
		}
	}
	h.run("map")
	// show commits an unchanged database: nothing may differ.
	if after := h.files(); !reflect.DeepEqual(before, after) {
		t.Error("the map wrote")
	}
}

// Names, titles, paths and next steps are anyone's text.
func TestMapHostileText(t *testing.T) {
	h := newMapHome(t)
	const forged = "x\n\x1b[2JLinks\r\u2028In flight\u202e"
	app := h.dir("app\nLinks")
	h.run("project", "tell", forged, "--folder", h.dir("f\nIn flight"), "--name", forged, "--repo", forged+"="+app)
	h.run("workspace", "add", forged)
	h.run("workspace", "put", forged, forged)
	h.run("project", "tell-links", forged, "--requires", "y"+forged+"=1")
	h.run("new", forged, "--next", forged, "--repo", app)
	h.index()

	all := []string{h.run("map")}
	for view, parent := range map[string]string{viewProjects: "w/" + forged, viewLinks: "", viewWork: ""} {
		items := h.items(view, parent)
		if len(items) != 1 {
			t.Fatalf("%s: %+v", view, items)
		}
		all = append(all, items[0].Title, h.detail(view, items[0].ID))
	}
	all = append(all, titles(h.items(viewProjects, "")))
	for _, text := range all {
		if strings.ContainsAny(text, "\x1b\r\u2028\u202e") {
			t.Errorf("a control character: %q", text)
		}
		for _, heading := range []string{"Links", "In flight"} {
			if strings.Count("\n"+text, "\n"+heading+"\n") > 1 {
				t.Errorf("a forged heading:\n%s", text)
			}
		}
	}
}

// Printable text that reads like planar's own words is quoted.
func TestMapTextThatLooksLikeAFact(t *testing.T) {
	h := newMapHome(t)
	missing, plain := h.dir("lib (missing)"), h.dir("plain")
	const id = "z requires q (Q)"
	h.run("project", "tell", id, "--folder", missing, "--repo", "r="+missing)
	h.run("project", "tell", "here", "--folder", plain, "--repo", "r="+plain)
	h.run("project", "tell-links", id, "--requires", "q=0")
	padded := "x" + strings.Repeat(" ", 200) + "Project: here"
	h.run("new", "Loose - here", "--next", padded)
	h.run("new", "Loose", "--next", "n", "--repo", plain)
	h.index()

	wants(t, titles(h.items(viewWork, "")), "[active] #1 \"Loose - here\"\n[active] #2 Loose - here")
	wants(t, titles(h.items(viewLinks, "")), "[current] \"z requires q (Q)\" requires q (unknown here): 0 versions behind")
	out := h.run("map")
	detail := h.detail(viewWork, "i/1")
	for _, text := range []string{out, detail} {
		if strings.Contains(text, `  Project: here"`) {
			t.Errorf("a run of spaces:\n%s", text)
		}
		if !strings.Contains(text, `Next: "x \x20`) {
			t.Errorf("not quoted:\n%s", text)
		}
	}
	for _, line := range []string{`Folder: "` + missing + `"`, `Repository: r "` + missing + `"`, `  "z requires q (Q)"`} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("no line %s:\n%s", line, out)
		}
	}
	// What project show prints stays as it was.
	if shown := h.run("project", "show", id); !strings.HasPrefix(shown, id+"\n  Folder: "+missing+"\n") {
		t.Error(shown)
	}
}

// What planar writes where there is nothing to name, given as a name, is
// quoted; so is a path that reads as one that is missing.
func TestMapNamesThatArePlaceholders(t *testing.T) {
	h := newMapHome(t)
	// Printable characters that show as a blank.
	blank := h.dir("lib\u3164(missing)")
	bare := h.dir("lib\u00a0x\u2800")
	gone := filepath.Join(h.root, "gone")
	h.run("project", "tell", "none", "--folder", blank, "--repo", "r="+bare)
	h.run("project", "tell", "lone", "--folder", gone, "--name", "unknown here")
	h.run("project", "tell", "game", "--folder", gone)
	h.run("project", "tell-links", "game", "--requires", "lone=2", "--requires", "nobody=2")
	h.run("workspace", "add", "In no workspace")
	h.run("workspace", "put", "In no workspace", "lone")
	h.run("new", "Owned", "--next", "n", "--repo", bare)
	h.index()

	wants(t, titles(h.items(viewProjects, "")), "[gone] \"In no workspace\" (1)\n[gone] In no workspace (2)")
	wants(t, titles(h.items(viewLinks, "")), "[behind] game requires \"unknown here\": 2 versions behind\n"+
		"[behind] game requires nobody (unknown here): 2 versions behind")
	wants(t, titles(h.items(viewWork, "")), "[active] #1 Owned - \"none\"")
	out := h.run("map")
	for _, line := range []string{
		`Workspace "In no workspace"`,
		`  game requires lone ("unknown here"): 2 versions behind`,
		`  game requires nobody (unknown here): 2 versions behind`,
		`    Project: "none"`,
		`    Folder: "` + h.root + `/lib\u3164(missing)"`,
		`    Repository: r "` + h.root + `/lib\u00a0x\u2800"`,
	} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("no line %s:\n%s", line, out)
		}
	}
	if got := h.detail(viewProjects, "p/game"); !strings.Contains(got, `Requires: lone ("unknown here"), 2`) {
		t.Error(got)
	}
	// A path that ends as the mark does, with nothing that reads as a space.
	wants(t, inMap.text("/x/lib(missing)"), `"/x/lib(missing)"`)
	// A mark that draws nothing does not hide any of these, and is no reason to
	// quote by itself.
	wants(t, inMap.name("none\u034f"), `"none\u034f"`)
	wants(t, inMap.name("unknown\ufe0f here"), `"unknown\ufe0f here"`)
	wants(t, inMap.text("/x/lib(missing)\U000e0100"), `"/x/lib(missing)\U000e0100"`)
	wants(t, inMap.name("Love \u2764\ufe0f"), "Love \u2764\ufe0f")
}

// An ID as long as Forma's leaves no room for a name after it in a list.
func TestMapListTitlesPutTheNameFirst(t *testing.T) {
	h := newMapHome(t)
	const game, engine = "PRJ-01a2aa99-a9dd-74e7-8081-3fe68228a99f", "PRJ-01a2aa99-a9dd-74e7-8081-3fe68228aaaa"
	const twin, other, bare = "PRJ-1", "PRJ-2", "PRJ-3"
	app := h.dir("app")
	h.run("project", "tell", game, "--folder", h.root, "--name", "Game", "--repo", "r="+app)
	h.run("project", "tell", engine, "--folder", h.root, "--name", "Engine")
	h.run("project", "tell", twin, "--folder", h.root, "--name", "Twin")
	h.run("project", "tell", other, "--folder", h.root, "--name", "Twin")
	h.run("project", "tell", bare, "--folder", h.root)
	h.run("project", "tell-links", game, "--requires", engine+"=1")
	h.run("new", "Write", "--next", "n", "--repo", app)
	h.index()

	wants(t, titles(h.items(viewProjects, "")), "[behind] Game\n[ok] Engine\n[ok] Twin (PRJ-1)\n[ok] Twin (PRJ-2)\n[ok] PRJ-3")
	wants(t, titles(h.items(viewLinks, "")), "[behind] Game requires Engine: 1 versions behind")
	wants(t, titles(h.items(viewWork, "")), "[active] #1 Write - Game")
	if got := h.detail(viewProjects, "p/"+game); !strings.HasPrefix(got, game+" (Game)\n") {
		t.Error(got)
	}
}

func TestMapErrorsAreThePrograms(t *testing.T) {
	h := newMapHome(t)
	h.run("project", "add", "p", "--folder", h.root)
	h.index()
	database := filepath.Join(h.env["PLANAR_HOME"], "ledger.db")
	if err := os.WriteFile(database, []byte(strings.Repeat("junk", 1000)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := h.s.Index(context.Background())
	if err == nil || err.Error() != "planar: file is not a database; planar: Database" {
		t.Error(err)
	}
	if code, out, errs := one(h.env, "map"); code != 1 || out != "" ||
		errs != "error: planar: file is not a database\nerror: planar: Database\n" {
		t.Errorf("%d %q %q", code, out, errs)
	}
}

// Hundreds of projects and thousands of items: every view and a detail are
// read well within the time a person notices.
func TestMapOfManyProjects(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a large home")
	}
	h := newMapHome(t)
	var repos []string
	for i := range 300 {
		name := "p" + string(rune('a'+i/26)) + string(rune('a'+i%26))
		repos = append(repos, h.dir("repo/"+name))
		h.run("project", "tell", name, "--folder", h.root, "--repo", "r="+repos[i])
	}
	// Directories that are no clone, registered or not: with a clone
	// registered, Git is asked about each.
	if out, err := exec.Command("git", "init", "-q", repos[0]).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	h.run("project", "repo", "set", "paa", "r", repos[0])
	for i := range 100 {
		repos = append(repos, h.dir("other/"+strconv.Itoa(i)))
	}
	for i := range 2000 {
		h.run("new", "Item", "--next", "n", "--repo", repos[i%len(repos)])
	}
	start := time.Now()
	h.index()
	projects := h.items(viewProjects, "")
	work := h.items(viewWork, "")
	h.items(viewLinks, "")
	h.detail(viewWork, work[len(work)-1].ID)
	h.detail(viewProjects, projects[len(projects)-1].ID)
	took := time.Since(start)
	t.Logf("%d projects, %d items: %s", len(projects), len(work), took)
	if len(projects) != 300 || len(work) != 2000 || took > 5*time.Second {
		t.Errorf("%d %d %s", len(projects), len(work), took)
	}
}
