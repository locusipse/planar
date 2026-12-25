// The registry of this machine's projects, kept in the database in Planar's
// home. A project's ID is the teller's; Planar gives it no meaning. Nothing
// here opens a project's files: Git is asked only about repositories.

package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/locusipse/planar/internal/store"
)

// The failures of the registry.
const (
	ErrDuplicateRepository = store.Error("DuplicateRepository")
	ErrInvalidLink         = store.Error("InvalidLink")
	ErrInvalidProject      = store.Error("InvalidProject")
	ErrInvalidRepository   = store.Error("InvalidRepository")
	ErrLedgerNotAllowed    = store.Error("LedgerNotAllowed")
	ErrProjectExists       = store.Error("ProjectExists")
	ErrRepositoryHeld      = store.Error("RepositoryHeld")
	ErrUnknownProject      = store.Error("UnknownProject")
	ErrUnknownRepository   = store.Error("UnknownRepository")
	ErrUnknownWorkspace    = store.Error("UnknownWorkspace")
	ErrWorkspaceExists     = store.Error("WorkspaceExists")
)

// HeldError is the refusal of a repository that another project holds.
type HeldError struct {
	Path string
	By   ProjectRef
}

func (e *HeldError) Error() string { return string(ErrRepositoryHeld) }

// ProjectRef names a project.
type ProjectRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Project is a project as the registry answers it.
type Project struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Folder       string              `json:"folder"`
	Workspace    *string             `json:"workspace"`
	Repositories []ProjectRepository `json:"repositories"`
	Requires     []Requirement       `json:"requires"`
	RequiredBy   []Dependent         `json:"required_by"`
}

// ProjectRepository is a repository of a project. Present reports whether its
// path is a directory now.
type ProjectRepository struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Present bool   `json:"present"`
}

// Requirement is what a project requires of another. Name is nil when this
// machine does not know the other project, VersionsBehind when unknown.
type Requirement struct {
	Project        string  `json:"project"`
	Name           *string `json:"name"`
	Known          bool    `json:"known"`
	VersionsBehind *int64  `json:"versions_behind"`
	Resolves       bool    `json:"resolves"`
}

// Dependent is a project that requires this one.
type Dependent struct {
	Project        string `json:"project"`
	Name           string `json:"name"`
	VersionsBehind *int64 `json:"versions_behind"`
	Resolves       bool   `json:"resolves"`
}

// InFlight is a work item of the home ledger that names a project's repository.
type InFlight struct {
	ID           int64    `json:"id"`
	Status       string   `json:"status"`
	Title        string   `json:"title"`
	NextStep     string   `json:"next_step"`
	Repositories []string `json:"repositories"`
}

// Workspace is a named group of projects.
type Workspace struct {
	Name     string       `json:"name"`
	Projects []ProjectRef `json:"projects"`
}

// Answer is which project a directory belongs to; Project and Repository are
// nil when none does. MovedFrom is the repository's former path when this
// question corrected it.
type Answer struct {
	Directory  string
	Project    *Project
	Repository *ProjectRepository
	MovedFrom  *string
}

type needs struct {
	Requires string `json:"requires"`
	Behind   *int64 `json:"behind"`
	Resolves bool   `json:"resolves"`
}

type entry struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Folder       string             `json:"folder"`
	Workspace    *string            `json:"workspace"`
	Repositories []store.Repository `json:"repositories"`
	Links        []needs            `json:"links"`
}

type registry struct {
	ID         string   `json:"id"`
	Workspaces []string `json:"workspaces"`
	Projects   []entry  `json:"projects"`
}

func (r *registry) find(id string) *entry {
	for i := range r.Projects {
		if r.Projects[i].ID == id {
			return &r.Projects[i]
		}
	}
	return nil
}

// project is how one entry is answered.
func (r *registry) project(p *entry) Project {
	answer := Project{ID: p.ID, Name: p.Name, Folder: p.Folder, Workspace: p.Workspace,
		Repositories: []ProjectRepository{}, Requires: []Requirement{}, RequiredBy: []Dependent{}}
	for _, repo := range p.Repositories {
		answer.Repositories = append(answer.Repositories, ProjectRepository{Name: repo.Name, Path: repo.Path, Present: isDirectory(repo.Path)})
	}
	for _, l := range p.Links {
		need := Requirement{Project: l.Requires, VersionsBehind: l.Behind, Resolves: l.Resolves}
		if other := r.find(l.Requires); other != nil {
			need.Known, need.Name = true, &other.Name
		}
		answer.Requires = append(answer.Requires, need)
	}
	for _, other := range r.Projects {
		for _, l := range other.Links {
			if l.Requires == p.ID {
				answer.RequiredBy = append(answer.RequiredBy, Dependent{other.ID, other.Name, l.Behind, l.Resolves})
			}
		}
	}
	return answer
}

// withRegistry runs action on the registry in one transaction. A command that
// does not create leaves a home without a database as it is.
func (e *Env) withRegistry(creates bool, action func(*store.Ledger, *registry) error) error {
	p, err := e.Paths(Location{reads: !creates})
	if err != nil {
		return err
	}
	return onRegistry(p, true, action)
}

// onRegistry runs action on the registry of the ledger at p. Without keep the
// transaction is rolled back, so that nothing is written, a migration included.
func onRegistry(p Paths, keep bool, action func(*store.Ledger, *registry) error) error {
	var db *store.Ledger
	var err error
	if p.Absent {
		db, err = store.OpenEmpty()
	} else {
		db, err = store.Open(p.File, false)
	}
	if err != nil {
		return err
	}
	defer db.Close()
	reg, err := readRegistry(db)
	if err != nil {
		return err
	}
	// An ID made for this reading alone is no registry's.
	if p.Absent || !keep && db.AddedRegistry() {
		reg.ID = ""
	}
	if err := action(db, reg); err != nil {
		return err
	}
	if !keep {
		return nil
	}
	return db.Commit()
}

func readRegistry(db *store.Ledger) (*registry, error) {
	text, err := db.Registry()
	if err != nil {
		return nil, err
	}
	reg := &registry{}
	return reg, json.Unmarshal([]byte(text), reg)
}

// changed reads the registry again after a change and answers the project id.
func changed(db *store.Ledger, id string, into *Project) error {
	reg, err := readRegistry(db)
	if err != nil {
		return err
	}
	*into = reg.project(reg.find(id))
	return nil
}

// Projects is every project and the registry's ID, which is "" when the home
// has no database yet.
func (e *Env) Projects() (id string, projects []Project, err error) {
	projects = []Project{}
	err = e.withRegistry(false, func(_ *store.Ledger, reg *registry) error {
		id = reg.ID
		for i := range reg.Projects {
			projects = append(projects, reg.project(&reg.Projects[i]))
		}
		return nil
	})
	return id, projects, err
}

// Project is one project and the work in flight on its repositories.
func (e *Env) Project(id string) (project Project, items []InFlight, err error) {
	items = []InFlight{}
	err = e.withRegistry(false, func(db *store.Ledger, reg *registry) error {
		found := reg.find(id)
		if found == nil {
			return ErrUnknownProject
		}
		project = reg.project(found)
		all, clones, err := inPlay(db)
		if err != nil {
			return err
		}
		for i, owners := range e.owners(reg, all, clones) {
			if slices.Contains(owners, id) {
				items = append(items, all[i])
			}
		}
		return nil
	})
	return project, items, err
}

// cloneRoot is the directory a clone is named by, from its Git directory.
func cloneRoot(common string) string {
	if basename(common) == ".git" {
		if parent, ok := dirname(common); ok {
			return parent
		}
	}
	return common
}

// inPlay is the items of the ledger that are not done or transferred, and the
// clone of each path a commit was recorded under.
func inPlay(db *store.Ledger) ([]InFlight, map[string]string, error) {
	text, err := db.List(false)
	if err != nil {
		return nil, nil, err
	}
	var list struct {
		Items []struct {
			ID     int64             `json:"id"`
			Status string            `json:"status"`
			Title  any               `json:"title"`
			Next   any               `json:"next_step"`
			Repos  []json.RawMessage `json:"repos"`
		} `json:"work_items"`
	}
	if err := json.Unmarshal([]byte(text), &list); err != nil {
		return nil, nil, err
	}
	text, err = db.Clones()
	if err != nil {
		return nil, nil, err
	}
	clones := map[string]string{}
	if err := json.Unmarshal([]byte(text), &clones); err != nil {
		return nil, nil, err
	}
	items := []InFlight{}
	for _, item := range list.Items {
		repos := []string{}
		for _, raw := range item.Repos {
			var path string
			// A path that is not UTF-8 is written as an array of its bytes.
			if json.Unmarshal(raw, &path) == nil {
				repos = append(repos, path)
			}
		}
		title, _ := item.Title.(string)
		next, _ := item.Next.(string)
		items = append(items, InFlight{item.ID, item.Status, title, next, repos})
	}
	return items, clones, nil
}

// owners is, for each item, the IDs of the projects that have a repository the
// item names: by its path, another spelling of it, or another checkout of its
// clone. Each path is looked at once, however many items and projects.
func (e *Env) owners(reg *registry, items []InFlight, clones map[string]string) [][]string {
	// The projects of each repository, by path and file, and of each clone, and
	// the clones recorded for each path and file.
	paths, files := map[string][]string{}, map[string][]string{}
	pathClones, fileClones := map[string][]string{}, map[string][]string{}
	roots, rootFiles := map[string][]string{}, map[string][]string{}
	add := func(index map[string][]string, key, id string) {
		if key != "" {
			index[key] = append(index[key], id)
		}
	}
	for _, p := range reg.Projects {
		for _, r := range p.Repositories {
			add(paths, r.Path, p.ID)
			add(files, identity(r.Path), p.ID)
			if r.Clone != "" {
				add(pathClones, r.Path, r.Clone)
				add(fileClones, identity(r.Path), r.Clone)
				add(roots, cloneRoot(r.Clone), p.ID)
				add(rootFiles, identity(cloneRoot(r.Clone)), p.ID)
			}
		}
	}
	// The projects of each path an item names, looked up once; unknown are the
	// paths only Git can tell of.
	known := map[string][]string{}
	var unknown []string
	for _, item := range items {
		for _, path := range item.Repositories {
			if _, seen := known[path]; seen || !filepath.IsAbs(path) {
				continue
			}
			file := identity(path)
			answer := slices.Concat(paths[path], files[file])
			// A registered path may be a checkout of a clone that another
			// project holds, so Git is asked unless the clone is at hand.
			clone, recorded := clones[path]
			if !recorded {
				clone, recorded = cloneAt(path, slices.Concat(pathClones[path], fileClones[file]))
			}
			if recorded {
				answer = slices.Concat(answer, roots[clone], rootFiles[identity(clone)])
			} else if len(roots) > 0 && isDirectory(path) {
				unknown = append(unknown, path)
			}
			known[path] = answer
		}
	}
	for i, clone := range e.clonesOf(unknown) {
		if clone != "" {
			known[unknown[i]] = slices.Concat(known[unknown[i]], roots[clone], rootFiles[identity(clone)])
		}
	}
	owners := make([][]string, len(items))
	for i, item := range items {
		for _, path := range item.Repositories {
			owners[i] = append(owners[i], known[path]...)
		}
		slices.Sort(owners[i])
		owners[i] = slices.Compact(owners[i])
	}
	return owners
}

// cloneAt is the recorded clone that is still the Git directory of the work
// tree at path, without asking Git.
func cloneAt(path string, recorded []string) (root string, ok bool) {
	for _, common := range recorded {
		if isDirectory(common) && sameFile(common, filepath.Join(path, ".git")) {
			return cloneRoot(common), true
		}
	}
	return "", false
}

// gitsAtOnce is how many Git processes clonesOf runs together.
const gitsAtOnce = 16

// clonesOf is the clone that holds each directory, "" for one in none.
func (e *Env) clonesOf(dirs []string) []string {
	clones := make([]string, len(dirs))
	var wait sync.WaitGroup
	free := make(chan struct{}, gitsAtOnce)
	for i, dir := range dirs {
		free <- struct{}{}
		wait.Go(func() {
			defer func() { <-free }()
			if common, err := e.gitAt(dir, "rev-parse", "--path-format=absolute", "--git-common-dir"); err == nil {
				clones[i] = cloneRoot(common)
			}
		})
	}
	wait.Wait()
	return clones
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// gone reports that nothing is at path. A path that cannot be looked at is not
// gone.
func gone(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// lost reports that nothing is at path and nothing will be there again by
// itself. A volume that is not mounted takes its paths with it and brings them
// back.
func lost(path string) bool {
	if rest, ok := strings.CutPrefix(path, "/Volumes/"); ok {
		if volume, _, _ := strings.Cut(rest, "/"); gone("/Volumes/" + volume) {
			return false
		}
	}
	return gone(path)
}

// sameFile reports that two paths name one file, however they are spelled.
func sameFile(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

// sameRepository reports that two entries are one repository: one directory,
// or two checkouts of one clone.
func sameRepository(a, b store.Repository) bool {
	return a.Path == b.Path || sameFile(a.Path, b.Path) || a.Clone != "" && b.Clone != "" && sameFile(a.Clone, b.Clone)
}

// gitAt asks Git about dir, whatever repository the environment names.
func (e *Env) gitAt(dir string, args ...string) (string, error) {
	command := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...)
	command.WaitDelay = time.Second
	command.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return name == "GIT_DIR" || name == "GIT_WORK_TREE" || name == "GIT_COMMON_DIR"
	})
	out, err := command.Output()
	return strings.TrimRight(string(out), "\n"), err
}

// checkout is what Git says of a directory: the work tree that holds it, "" in
// a bare repository, and the clone's Git directory.
type checkout struct{ top, common string }

// checkoutOf is nil for a directory outside every repository, or without Git.
func (e *Env) checkoutOf(dir string) *checkout {
	ask := func(option string) string {
		out, err := e.gitAt(dir, "rev-parse", "--path-format=absolute", option)
		if err != nil || out == "" {
			return ""
		}
		real, err := realPath(out)
		if err != nil {
			return ""
		}
		return real
	}
	common := ask("--git-common-dir")
	if common == "" {
		return nil
	}
	return &checkout{top: ask("--show-toplevel"), common: common}
}

// still reports that now, read at the path of r, is the repository r was told
// of: the same directory, or a clone with the commit last seen there.
func (e *Env) still(r, now store.Repository) bool {
	if r.Directory == "" || r.Directory == now.Directory {
		return true
	}
	if r.Head == "" {
		return false
	}
	_, err := e.gitAt(now.Path, "cat-file", "-e", r.Head+"^{commit}")
	return err == nil
}

// identity is the file system's name for a directory, which a move within one
// file system keeps and a second clone does not share.
func identity(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
}

// absolute is path made absolute and canonical; its final parts need not
// exist.
func (e *Env) absolute(path string) (string, error) {
	if !utf8.ValidString(path) {
		return "", ErrInvalidUTF8
	}
	real, err := e.canonical(e.abs(path))
	if err != nil {
		return "", err
	}
	return filepath.Clean(real), nil
}

// repository is the entry for a repository told to be at path. A path inside a
// Git work tree names that work tree.
func (e *Env) repository(name, path string) (store.Repository, error) {
	r := store.Repository{Name: name}
	if name == "" || strings.Contains(name, "=") || path == "" {
		return r, ErrInvalidRepository
	}
	if !utf8.ValidString(name) {
		return r, ErrInvalidUTF8
	}
	real, err := e.absolute(path)
	if err != nil {
		return r, err
	}
	r.Path = real
	if gone(real) {
		return r, nil
	}
	if !isDirectory(real) {
		return r, ErrInvalidRepository
	}
	co := e.checkoutOf(real)
	if co == nil || co.top == "" && co.common != real {
		return r, nil
	}
	if co.top != "" {
		r.Path = co.top
	}
	r.Clone = co.common
	r.Directory = identity(co.common)
	if url, err := e.gitAt(r.Path, "config", "--get", "remote.origin.url"); err == nil && url != "" {
		r.Origin = fmt.Sprintf("%x", sha256.Sum256([]byte(url)))
	}
	r.Head, _ = e.gitAt(r.Path, "rev-parse", "--verify", "--quiet", "HEAD")
	return r, nil
}

// told is the entry to keep for a repository the registry holds as current and
// is told of again as r. A path where nothing is never replaces one that
// exists, nor what is known of the same path.
func told(current *store.Repository, r store.Repository) store.Repository {
	if current != nil && gone(r.Path) && (current.Path == r.Path || !gone(current.Path)) {
		return *current
	}
	return r
}

// free refuses the repositories of project id that another project holds, or
// that are one repository under two names.
func free(reg *registry, id string, set []store.Repository) error {
	for i, r := range set {
		for _, other := range reg.Projects {
			if other.ID != id && slices.ContainsFunc(other.Repositories, func(o store.Repository) bool { return sameRepository(r, o) }) {
				return &HeldError{Path: r.Path, By: ProjectRef{other.ID, other.Name}}
			}
		}
		if slices.ContainsFunc(set[:i], func(o store.Repository) bool { return o.Name == r.Name || sameRepository(r, o) }) {
			return ErrDuplicateRepository
		}
	}
	return nil
}

func held(p *entry, name string) *store.Repository {
	if p != nil {
		for i := range p.Repositories {
			if p.Repositories[i].Name == name {
				return &p.Repositories[i]
			}
		}
	}
	return nil
}

func (e *Env) projectText(id, folder string, name *string) (string, error) {
	if id == "" {
		return "", ErrInvalidProject
	}
	if !utf8.ValidString(id) || name != nil && !utf8.ValidString(*name) {
		return "", ErrInvalidUTF8
	}
	if folder == "" {
		return "", ErrInvalidProject
	}
	return e.absolute(folder)
}

// Tell records everything a program knows of one project: its folder, its name
// when it has one (nil keeps the current), and all its repositories, each
// "NAME=PATH", or "NAME" to keep the path already held. What it does not name
// is removed. Telling the same again changes nothing.
func (e *Env) Tell(id, folder string, name *string, repos []string) (project Project, err error) {
	folder, err = e.projectText(id, folder, name)
	if err != nil {
		return project, err
	}
	var set []store.Repository
	var keep []string // names told without a path
	for _, spec := range repos {
		repo, path, found := strings.Cut(spec, "=")
		if !found {
			if repo == "" {
				return project, ErrInvalidRepository
			}
			keep = append(keep, repo)
			continue
		}
		r, err := e.repository(repo, path)
		if err != nil {
			return project, err
		}
		set = append(set, r)
	}
	err = e.withRegistry(true, func(db *store.Ledger, reg *registry) error {
		current := reg.find(id)
		for i, r := range set {
			set[i] = told(held(current, r.Name), r)
		}
		for _, repo := range keep {
			if r := held(current, repo); r != nil {
				set = append(set, *r)
			}
		}
		if err := free(reg, id, set); err != nil {
			return err
		}
		display := ""
		if name != nil {
			display = *name
		} else if current != nil {
			display = current.Name
		}
		if err := db.PutProject(id, folder, display); err != nil {
			return err
		}
		if err := db.DeleteRepository(id, ""); err != nil {
			return err
		}
		for _, r := range set {
			if err := db.PutRepository(id, r); err != nil {
				return err
			}
		}
		return changed(db, id, &project)
	})
	return project, err
}

// AddProject adds a project that the registry does not hold yet.
func (e *Env) AddProject(id, folder string, name *string) (project Project, err error) {
	folder, err = e.projectText(id, folder, name)
	if err != nil {
		return project, err
	}
	err = e.withRegistry(true, func(db *store.Ledger, reg *registry) error {
		if reg.find(id) != nil {
			return ErrProjectExists
		}
		display := ""
		if name != nil {
			display = *name
		}
		if err := db.PutProject(id, folder, display); err != nil {
			return err
		}
		return changed(db, id, &project)
	})
	return project, err
}

// UpdateProject corrects a project's folder or name; nil keeps the current.
func (e *Env) UpdateProject(id string, folder, name *string) (project Project, err error) {
	var to string
	if folder != nil {
		if to, err = e.projectText(id, *folder, name); err != nil {
			return project, err
		}
	}
	if name != nil && !utf8.ValidString(*name) {
		return project, ErrInvalidUTF8
	}
	err = e.withRegistry(false, func(db *store.Ledger, reg *registry) error {
		current := reg.find(id)
		if current == nil {
			return ErrUnknownProject
		}
		if folder == nil {
			to = current.Folder
		}
		display := current.Name
		if name != nil {
			display = *name
		}
		if err := db.PutProject(id, to, display); err != nil {
			return err
		}
		return changed(db, id, &project)
	})
	return project, err
}

// ForgetProject removes a project from the registry. It deletes no file.
func (e *Env) ForgetProject(id string) error {
	return e.withRegistry(false, func(db *store.Ledger, reg *registry) error {
		if reg.find(id) == nil {
			return ErrUnknownProject
		}
		return db.DeleteProject(id)
	})
}

// SetRepository adds a repository to a project, or corrects the path of the
// one that has its name.
func (e *Env) SetRepository(id, name, path string) (project Project, err error) {
	r, err := e.repository(name, path)
	if err != nil {
		return project, err
	}
	err = e.withRegistry(false, func(db *store.Ledger, reg *registry) error {
		current := reg.find(id)
		if current == nil {
			return ErrUnknownProject
		}
		// Explicit correction always works, also to a path not there yet.
		if old := held(current, name); old != nil && old.Path == r.Path && gone(r.Path) {
			r = *old
		}
		// Only the one set is checked: what else the project holds never
		// stands in the way of a correction.
		if err := free(reg, id, []store.Repository{r}); err != nil {
			return err
		}
		if slices.ContainsFunc(current.Repositories, func(o store.Repository) bool { return o.Name != name && sameRepository(r, o) }) {
			return ErrDuplicateRepository
		}
		if err := db.PutRepository(id, r); err != nil {
			return err
		}
		return changed(db, id, &project)
	})
	return project, err
}

// ForgetRepository removes one repository from a project.
func (e *Env) ForgetRepository(id, name string) (project Project, err error) {
	err = e.withRegistry(false, func(db *store.Ledger, reg *registry) error {
		current := reg.find(id)
		if current == nil {
			return ErrUnknownProject
		}
		if held(current, name) == nil {
			return ErrUnknownRepository
		}
		if err := db.DeleteRepository(id, name); err != nil {
			return err
		}
		return changed(db, id, &project)
	})
	return project, err
}

// TellLinks replaces all that a project requires. Each link is
// "PROJECT=BEHIND" or "PROJECT=BEHIND,broken", where BEHIND is a number of
// versions or "unknown"; the ID ends at the last "=".
func (e *Env) TellLinks(id string, requires []string) (project Project, err error) {
	var links []needs
	for _, spec := range requires {
		at := strings.LastIndexByte(spec, '=')
		if at <= 0 {
			return project, ErrInvalidLink
		}
		if !utf8.ValidString(spec) {
			return project, ErrInvalidUTF8
		}
		behind, state, broken := strings.Cut(spec[at+1:], ",")
		l := needs{Requires: spec[:at], Resolves: !broken}
		if broken && state != "broken" || l.Requires == id ||
			slices.ContainsFunc(links, func(o needs) bool { return o.Requires == l.Requires }) {
			return project, ErrInvalidLink
		}
		if behind != "unknown" {
			n, err := strconv.ParseUint(behind, 10, 63)
			if err != nil {
				return project, ErrInvalidLink
			}
			versions := int64(n)
			l.Behind = &versions
		}
		links = append(links, l)
	}
	err = e.withRegistry(false, func(db *store.Ledger, reg *registry) error {
		if reg.find(id) == nil {
			return ErrUnknownProject
		}
		if err := db.DeleteLinks(id); err != nil {
			return err
		}
		for _, l := range links {
			if err := db.PutLink(id, l.Requires, l.Behind, l.Resolves); err != nil {
				return err
			}
		}
		return changed(db, id, &project)
	})
	return project, err
}

// Workspaces is every workspace with its projects.
func (e *Env) Workspaces() (workspaces []Workspace, err error) {
	err = e.withRegistry(false, func(_ *store.Ledger, reg *registry) error {
		workspaces = workspacesOf(reg)
		return nil
	})
	return workspaces, err
}

func workspacesOf(reg *registry) []Workspace {
	workspaces := []Workspace{}
	for _, name := range reg.Workspaces {
		w := Workspace{Name: name, Projects: []ProjectRef{}}
		for _, p := range reg.Projects {
			if p.Workspace != nil && *p.Workspace == name {
				w.Projects = append(w.Projects, ProjectRef{p.ID, p.Name})
			}
		}
		workspaces = append(workspaces, w)
	}
	return workspaces
}

// workspaces changes the workspaces and answers them as they are after.
func (e *Env) workspaces(creates bool, change func(*store.Ledger, *registry) error) (workspaces []Workspace, err error) {
	err = e.withRegistry(creates, func(db *store.Ledger, reg *registry) error {
		if err := change(db, reg); err != nil {
			return err
		}
		after, err := readRegistry(db)
		if err != nil {
			return err
		}
		workspaces = workspacesOf(after)
		return nil
	})
	return workspaces, err
}

func workspaceName(name string) error {
	if !utf8.ValidString(name) {
		return ErrInvalidUTF8
	}
	return nil
}

// AddWorkspace adds an empty workspace.
func (e *Env) AddWorkspace(name string) ([]Workspace, error) {
	if err := workspaceName(name); err != nil {
		return nil, err
	}
	return e.workspaces(true, func(db *store.Ledger, reg *registry) error {
		if slices.Contains(reg.Workspaces, name) {
			return ErrWorkspaceExists
		}
		return db.AddWorkspace(name)
	})
}

// RenameWorkspace renames a workspace.
func (e *Env) RenameWorkspace(name, to string) ([]Workspace, error) {
	if err := workspaceName(to); err != nil {
		return nil, err
	}
	return e.workspaces(false, func(db *store.Ledger, reg *registry) error {
		if !slices.Contains(reg.Workspaces, name) {
			return ErrUnknownWorkspace
		}
		if to != name && slices.Contains(reg.Workspaces, to) {
			return ErrWorkspaceExists
		}
		return db.RenameWorkspace(name, to)
	})
}

// RemoveWorkspace removes a workspace and leaves its projects.
func (e *Env) RemoveWorkspace(name string) ([]Workspace, error) {
	return e.workspaces(false, func(db *store.Ledger, reg *registry) error {
		if !slices.Contains(reg.Workspaces, name) {
			return ErrUnknownWorkspace
		}
		return db.DeleteWorkspace(name)
	})
}

// PutInWorkspace moves a project into a workspace, or with "" out of the one
// it is in.
func (e *Env) PutInWorkspace(name, id string) ([]Workspace, error) {
	return e.workspaces(false, func(db *store.Ledger, reg *registry) error {
		if name != "" && !slices.Contains(reg.Workspaces, name) {
			return ErrUnknownWorkspace
		}
		if reg.find(id) == nil {
			return ErrUnknownProject
		}
		return db.SetWorkspace(id, name)
	})
}

// Which answers the project whose repository holds dir, "" for the current
// directory: the innermost repository that contains it, or the one whose clone
// it is a worktree of. A repository found to have moved is corrected.
func (e *Env) Which(dir string) (answer Answer, err error) {
	if dir == "" {
		dir = "."
	}
	real, err := realPath(e.abs(dir))
	if err != nil {
		return answer, err
	}
	if !isDirectory(real) {
		return answer, &os.PathError{Op: "open", Path: real, Err: syscall.ENOTDIR}
	}
	answer.Directory = real
	co := e.checkoutOf(real)
	err = e.withRegistry(false, func(db *store.Ledger, reg *registry) error {
		set := func(p *entry, name string) {
			project := reg.project(p)
			answer.Project = &project
			i := slices.IndexFunc(project.Repositories, func(r ProjectRepository) bool { return r.Name == name })
			answer.Repository = &project.Repositories[i]
		}
		p, r, holder := contains(reg, real)
		// A work tree deeper than the repository that contains it is a
		// repository of its own: a worktree, or one that moved there.
		if co != nil && co.top != "" && len(holder) < len(co.top) {
			for i := range reg.Projects {
				for _, other := range reg.Projects[i].Repositories {
					if other.Clone != "" && sameFile(other.Clone, co.common) {
						set(&reg.Projects[i], other.Name)
						return nil
					}
				}
			}
			found, moved, from, err := e.moved(reg, co)
			if err != nil {
				return err
			}
			if found != nil {
				if err := db.PutRepository(found.ID, moved); err != nil {
					return err
				}
				*held(found, moved.Name) = moved
				set(found, moved.Name)
				answer.MovedFrom = &from
				return nil
			}
		}
		if p == nil {
			return nil
		}
		// Keep the evidence of a later move current, unless another
		// repository is now at the path: that of the one that was told stays.
		if co != nil && co.top == holder {
			now, err := e.repository(r.Name, r.Path)
			if err == nil && e.still(*r, now) && now.Clone != "" && now.Path == r.Path && now != *r {
				if err := db.PutRepository(p.ID, now); err != nil {
					return err
				}
			}
		}
		set(p, r.Name)
		return nil
	})
	return answer, err
}

// contains is the innermost repository that is dir or holds it, and the path
// by which dir has it.
func contains(reg *registry, dir string) (*entry, *store.Repository, string) {
	type found struct {
		p    *entry
		r    *store.Repository
		info os.FileInfo
	}
	var all []found
	for i := range reg.Projects {
		p := &reg.Projects[i]
		for j := range p.Repositories {
			if info, err := os.Stat(p.Repositories[j].Path); err == nil {
				all = append(all, found{p, &p.Repositories[j], info})
			}
		}
	}
	for at := dir; ; at = filepath.Dir(at) {
		if info, err := os.Stat(at); err == nil {
			for _, f := range all {
				if os.SameFile(info, f.info) {
					return f.p, f.r, at
				}
			}
		}
		if at == filepath.Dir(at) {
			return nil, nil, ""
		}
	}
}

// moved is the one repository that is now the clone of co: its recorded path
// and Git directory are lost, the clone has the commit last seen there, and it
// is the same directory moved, or else has the same origin. With none, or more
// than one, it answers none.
func (e *Env) moved(reg *registry, co *checkout) (*entry, store.Repository, string, error) {
	var none store.Repository
	root := co.top
	if basename(co.common) == ".git" {
		if parent := cloneRoot(co.common); isDirectory(parent) {
			root = parent
		}
	}
	type match struct {
		p *entry
		r store.Repository
	}
	var missing []match
	for i := range reg.Projects {
		for _, r := range reg.Projects[i].Repositories {
			if r.Head != "" && lost(r.Path) && (r.Clone == "" || lost(r.Clone)) {
				missing = append(missing, match{&reg.Projects[i], r})
			}
		}
	}
	if len(missing) == 0 {
		return nil, none, "", nil
	}
	now, err := e.repository("moved", root)
	if err != nil {
		return nil, none, "", err
	}
	// What is registered already has not moved there.
	for _, p := range reg.Projects {
		if slices.ContainsFunc(p.Repositories, func(o store.Repository) bool { return sameRepository(now, o) }) {
			return nil, none, "", nil
		}
	}
	var sameDirectory, sameOrigin []match
	for _, m := range missing {
		if _, err := e.gitAt(now.Path, "cat-file", "-e", m.r.Head+"^{commit}"); err != nil {
			continue
		}
		if m.r.Directory != "" && m.r.Directory == now.Directory {
			sameDirectory = append(sameDirectory, m)
		}
		if m.r.Origin != "" && m.r.Origin == now.Origin {
			sameOrigin = append(sameOrigin, m)
		}
	}
	matches := sameDirectory
	if len(matches) == 0 {
		matches = sameOrigin
	}
	if len(matches) != 1 {
		return nil, none, "", nil
	}
	now.Name = matches[0].r.Name
	return matches[0].p, now, matches[0].r.Path, nil
}
