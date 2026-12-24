package store

import "strconv"

// The registry: projects, their repositories, what they require and the
// workspaces that group them.

// registryQuery is the whole registry as one document. It is small: a machine
// holds tens of projects.
const registryQuery = `SELECT json_object(
'id', (SELECT id FROM registry),
'workspaces', json((SELECT json_group_array(name ORDER BY name) FROM workspaces)),
'projects', json((SELECT json_group_array(json_object(
	'id', p.id, 'name', p.name, 'folder', p.folder, 'workspace', p.workspace,
	'repositories', json((SELECT json_group_array(json_object('name', r.name, 'path', r.path,
		'clone', r.clone, 'directory', r.directory, 'origin', r.origin, 'head', r.head) ORDER BY r.name)
		FROM project_repositories r WHERE r.project=p.id)),
	'links', json((SELECT json_group_array(json_object('requires', l.requires, 'behind', l.behind,
		'resolves', json(iif(l.resolves, 'true', 'false'))) ORDER BY l.requires)
		FROM project_links l WHERE l.project=p.id))
) ORDER BY p.id) FROM projects p)))`

// Registry is the registry as a JSON document.
func (l *Ledger) Registry() (string, error) { return l.scalar(registryQuery) }

// Clones is a JSON object from each path a commit was recorded under to the
// clone it belongs to.
func (l *Ledger) Clones() (string, error) {
	return l.scalar("SELECT json_group_object(path,clone) FROM clones")
}

// PutProject adds a project or replaces its folder and name. Its workspace and
// repositories are untouched.
func (l *Ledger) PutProject(id, folder, name string) error {
	return l.run(`INSERT INTO projects(id,folder,name) VALUES(?1,?2,?3)
ON CONFLICT(id) DO UPDATE SET folder=excluded.folder, name=excluded.name`, id, folder, name)
}

// DeleteProject removes a project with its repositories and links.
func (l *Ledger) DeleteProject(id string) error {
	return l.run("DELETE FROM projects WHERE id=?1", id)
}

// Repository is one repository of a project as the registry holds it.
type Repository struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Clone     string `json:"clone"`
	Directory string `json:"directory"`
	Origin    string `json:"origin"`
	Head      string `json:"head"`
}

// PutRepository adds a repository to a project or replaces the one of its name.
func (l *Ledger) PutRepository(project string, r Repository) error {
	return l.run(`INSERT INTO project_repositories(project,name,path,clone,directory,origin,head) VALUES(?1,?2,?3,?4,?5,?6,?7)
ON CONFLICT(project,name) DO UPDATE SET path=excluded.path, clone=excluded.clone, directory=excluded.directory,
origin=excluded.origin, head=excluded.head`, project, r.Name, r.Path, r.Clone, r.Directory, r.Origin, r.Head)
}

// DeleteRepository removes one repository of a project, or with name "" all.
func (l *Ledger) DeleteRepository(project, name string) error {
	return l.run("DELETE FROM project_repositories WHERE project=?1 AND (?2='' OR name=?2)", project, name)
}

// DeleteLinks removes everything a project requires.
func (l *Ledger) DeleteLinks(project string) error {
	return l.run("DELETE FROM project_links WHERE project=?1", project)
}

// PutLink records that project requires another. A nil behind is unknown.
func (l *Ledger) PutLink(project, requires string, behind *int64, resolves bool) error {
	count, flag := "", "0"
	if behind != nil {
		count = strconv.FormatInt(*behind, 10)
	}
	if resolves {
		flag = "1"
	}
	return l.run("INSERT INTO project_links(project,requires,behind,resolves) VALUES(?1,?2,CAST(nullif(?3,'') AS INTEGER),CAST(?4 AS INTEGER))",
		project, requires, count, flag)
}

// AddWorkspace adds an empty workspace.
func (l *Ledger) AddWorkspace(name string) error {
	return l.run("INSERT INTO workspaces(name) VALUES(?1)", name)
}

// RenameWorkspace renames a workspace; its projects stay in it.
func (l *Ledger) RenameWorkspace(name, to string) error {
	return l.run("UPDATE workspaces SET name=?2 WHERE name=?1", name, to)
}

// DeleteWorkspace removes a workspace; its projects stay, in none.
func (l *Ledger) DeleteWorkspace(name string) error {
	return l.run("DELETE FROM workspaces WHERE name=?1", name)
}

// SetWorkspace puts a project in a workspace, or with "" in none.
func (l *Ledger) SetWorkspace(project, workspace string) error {
	return l.run("UPDATE projects SET workspace=nullif(?2,'') WHERE id=?1", project, workspace)
}

// OpenEmpty opens a ledger that holds nothing and is kept nowhere, for a read
// of a ledger that does not exist.
func OpenEmpty() (*Ledger, error) { return Open(":memory:", false) }
