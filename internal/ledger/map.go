// The registry and the work in flight read together, for planar map. Nothing
// here writes.

package ledger

import "github.com/locusipse/planar/internal/store"

// Map is the registry of this machine and the home ledger's work in flight.
type Map struct {
	// Registry is the registry's ID, "" when the home has no database.
	Registry   string
	Workspaces []Workspace
	Projects   []MappedProject
	Items      []MappedItem
}

// MappedProject is a project, whether its folder is a directory now and the
// work in flight on it.
type MappedProject struct {
	Project
	FolderPresent bool       `json:"folder_present"`
	Work          []InFlight `json:"items"`
}

// MappedItem is a work item in flight and the projects it names.
type MappedItem struct {
	InFlight
	Projects []ProjectRef `json:"projects"`
}

// Map reads the registry and the work in flight of the home ledger. It writes
// nothing: a home without a database stays without one, an older database is
// not migrated, pending receipts stay and no path is corrected.
func (e *Env) Map() (Map, error) {
	p, err := e.Paths(Location{reads: true})
	if err != nil {
		return Map{}, err
	}
	// Receipts alone hold no project or item, and recording them would create
	// the database.
	p.Absent = p.Absent || missing(p.File)
	var reg *registry
	var items []InFlight
	var clones map[string]string
	err = onRegistry(p, false, func(db *store.Ledger, r *registry) (err error) {
		reg = r
		items, clones, err = inPlay(db)
		return err
	})
	if err != nil {
		return Map{}, err
	}
	// The database is closed: Git and the disk are asked without its lock.
	m := Map{Registry: reg.ID, Workspaces: workspacesOf(reg), Projects: []MappedProject{}, Items: []MappedItem{}}
	index := map[string]int{}
	for i := range reg.Projects {
		project := reg.project(&reg.Projects[i])
		index[project.ID] = i
		m.Projects = append(m.Projects, MappedProject{Project: project, FolderPresent: isDirectory(project.Folder), Work: []InFlight{}})
	}
	for i, owners := range e.owners(reg, items, clones) {
		item := MappedItem{InFlight: items[i], Projects: []ProjectRef{}}
		for _, id := range owners {
			project := &m.Projects[index[id]]
			project.Work = append(project.Work, items[i])
			item.Projects = append(item.Projects, ProjectRef{project.ID, project.Name})
		}
		m.Items = append(m.Items, item)
	}
	return m, nil
}
