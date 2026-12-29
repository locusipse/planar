# The home and the registry of projects

Planar keeps one home directory for a machine. Its database holds the ledger
used when a command names none, and the registry: which projects the machine
has, where their folders and repositories are, what they require of each other
and how they are grouped.

The registry is told. Another program, or a person, says what a project is;
Planar answers where it is. It never opens or parses a project's files, and it
deletes no file.

## The home

`PLANAR_HOME` names the home. Unset or empty, it is `~/.planar`. A relative
path, or an unset or relative `HOME` when the default is needed, is refused as
`InvalidPlanarHome`. The database is `ledger.db` in the home; the directory and
files are readable by their owner only.

A command that only reads, on a home with no database, creates nothing and
answers that nothing is there. `project tell`, `project add`, `workspace add`
and the ledger's writing commands create it. So do `planar home`, which answers
with the identity of a database that has to be kept, and `planar export`.

A ledger command that names a ledger (`--ledger`, `--directory`, `--database`
or `PLANAR_LEDGER`) uses that one. With none named it uses the home's.

The registry is always the home's. A registry command given `--ledger`,
`--directory` or `--database` is refused as `LedgerNotAllowed`.
`PLANAR_LEDGER` does not concern it and is ignored.

## Commands

| Command | What it does |
|---|---|
| `map` | [The map](#the-map): a terminal screen of projects, links and work in flight |
| `explorer [--port N] [--no-open]` | [The web page](#the-web-page) over the map, run by the separate program `planar-explorer` |
| `which [DIR]` | The project a directory belongs to (default: the current one) |
| `project tell ID --folder PATH [--name NAME] [--repo NAME[=PATH]]...` | Record everything known of a project |
| `project add ID --folder PATH [--name NAME]` | Add a project that is not there yet |
| `project list` | Every project, what it requires and what requires it |
| `project show ID` | One project, the same, and the work in flight on it |
| `project update ID [--folder PATH] [--name NAME]` | Correct a folder or a name |
| `project repo set ID NAME PATH` | Add a repository, or correct its path |
| `project repo forget ID NAME` | Remove a repository from a project |
| `project forget ID` | Forget a project |
| `project tell-links ID [--requires OTHER=BEHIND[,broken]]...` | Replace all that a project requires |
| `workspace list`, `add NAME`, `rename NAME TO`, `remove NAME` | The named groups of projects |
| `workspace put NAME ID`, `workspace take ID` | Put a project in a workspace, or take it out of its own |

A project's ID is the teller's: any non-empty text, to which Planar gives no
meaning. Relative paths are read from the current directory and stored
absolute, with symbolic links resolved. A path need not exist.

### Telling

`project tell` is one transaction and may be repeated: telling the same again
changes nothing.

- The repositories told replace those held. One left out is removed.
- `--repo NAME` with no path says the project still has the repository and keeps
  the path held. With nothing held under that name, it is ignored.
- A told path where nothing is does not replace a held path that exists. The
  result shows the path kept, so a teller can learn that a repository moved.
- Without `--name` the name held stays. The workspace and links stay.

### Repositories

A repository has a name, unique in its project, and a path. A path inside a Git
work tree names that work tree. A name may not hold `=`.

A repository belongs to one project. Two paths are one repository when they
reach one directory (a symbolic link, another case on a case-insensitive disk,
a trailing slash, `..`) or when they are checkouts of one clone, as a worktree
is. Adding a repository another project holds is refused as `RepositoryHeld`,
naming that project. Another clone of the same origin is a different
repository.

### Which project

`which` answers the project whose repository holds the directory, from any
depth; the innermost when registered repositories are nested. A directory in a
worktree of a registered repository belongs to it, wherever the worktree is.
No project is an answer, not a failure: exit 0, `"project": null`, or `none` as
text.

### A repository that moved

`which` corrects a path by itself, and reports it in `moved_from`, when all of
this holds for the clone the directory is in:

- the registered repository's path and clone are gone (a path that cannot be
  looked at is not gone, and neither is one under `/Volumes/NAME` while that
  volume is not mounted);
- the clone has the commit that was last seen at the registered path;
- it is the same directory, moved (the file system's identity of the Git
  directory is unchanged), or it has the same `origin` URL;
- exactly one registered repository matches. A directory that moved is
  preferred to one that only shares the origin.

A folder's name is never evidence, and a second clone takes nothing while the
recorded path exists. A repository with no commit when it was told, or moved
across file systems without an origin, is not recognised: correct it with
`project repo set`. A volume mounted elsewhere than under `/Volumes` looks gone
while it is not mounted.

A project folder that moved is not looked for: tell it again, or use
`project update --folder`.

### Links

`--requires OTHER=BEHIND` says the project requires `OTHER`, `BEHIND` versions
behind (a number, or `unknown`), and that the link resolves; `,broken` says it
does not. The ID ends at the last `=`. A project is named once, and not itself.
The required project need not be registered. Planar shows links and repairs
none.

### In flight

`project show` lists the items of the home ledger that are not done or
transferred and whose repositories (`--repo`, or an attributed commit's clone)
name one of the project's: by the same directory or a checkout of the same
clone. An item recorded under a path where a repository no longer is does not
match, and neither does one recorded with a relative path: give `--repo` an
absolute one.

## The map

`planar map` shows the registry and the home ledger's work in flight on one
terminal screen, in three views:

- **Projects**: the workspaces with their projects, then the projects in none
  (with no workspace, the projects alone). A project is marked `gone` when its
  folder or a repository is not there, else `broken` or `behind` when a link of
  it is, else `ok`. A workspace, and the group of projects in none, carries the
  worst of these that one of its projects has. Its detail is what `project show`
  prints.
- **Links**: which project requires which, broken ones first, then those
  behind, then those behind by an unknown number. Behind is not broken. A
  required project that is not registered is `unknown here`.
- **In flight**: the items of the ledger that are active or blocked, each with
  its projects and next step.

The lists call a project by its name, by its ID when it has none, and by both
when two would be called alike. The detail has the ID.

Text that others gave is quoted and escaped when it has unprintable characters,
and also when it could be read as Planar's own words: a run of spaces, or one at
either end, a quotation mark first, `(missing)` at the end, ` - `, ` (`,
` requires `, a label such as `Next: ` or a character that only shows as a blank.
A mark that draws nothing hides none of these.
In the names and IDs of projects and workspaces `, `, `: ` and parentheses are
marks too, and a name or ID that is `unknown here`, `none` or `In no workspace`
is quoted. So is any space in the name of a repository. A quotation
keeps no run of spaces: `\x20` stands for every second one. In the screen's
detail the facts below a project or item are indented, and the rest of a line
too long for the window is not.

`?` shows the keys, `/` filters what is loaded, `r` reads again and `q`
leaves. A database that is busy, newer or damaged shows the error any command
would report, on the screen after `r` and as that command's failure at start.

The map only reads. It creates no home and no database, corrects no path,
records no pending receipt and opens no project's files.

A ledger that an older release wrote is not migrated: `map` applies the
migrations in a transaction it rolls back. SQLite keeps a journal beside the
database for that moment, so the home must be writable, as for `project list`.

### Opening a project

`o` opens the selected project in [Forma](https://github.com/locusipse/forma):
it hands the terminal to `forma project open ID`, with the ID as one argument
and no shell between, and shows the map again when that ends. In the Links view
it opens the project that requires. In the In flight view it works on an item
that names exactly one project.

`forma` is the program of that name on `PATH`; no setting names another. When
there is none, or it fails, as with a command or project it does not know, the
screen says why and stays. Planar needs Forma for nothing else.

### Without a terminal

With standard input or output not a terminal, or `TERM=dumb`, `map` draws
nothing and prints the same facts as plain lines. With `--json` it prints, on a
terminal too, one [document of the whole map](#for-programs).

Exit codes and the refusal of `--ledger`, `--directory` and `--database` are
those of the other registry commands.

## The web page

`planar explorer [--port N] [--no-open]` opens a web page over the same map. The
page is a separate program,
[planar-explorer](https://github.com/locusipse/planar-explorer), which needs
Node.js 22 or later when built from source; its release archives bring their own.
`planar explorer` runs it in the foreground with the options given and exits
with its code; Ctrl-C ends it. The command becomes the program, so signals and
the terminal are the program's.

The program is the first of these:

1. the one `PLANAR_EXPLORER` names;
2. the one the [`explorer` setting](settings.md) names;
3. the one `PLANAR_INSTALLED_EXPLORER` names, set by what installed Planar;
4. `planar-explorer` in the folder of the running `planar`; when `planar` was
   started through a link, the folder of the real file, then the link's;
5. `planar-explorer` on `PATH`.

An older program that is also named `planar-explorer` does not take these
options and prints its own usage. When it is the one found, name the page's
program with `PLANAR_EXPLORER`, or remove the old one.

A `PLANAR_EXPLORER` or `PLANAR_INSTALLED_EXPLORER` that names no program,
when it is the one found, is a failure, and nothing else is tried. Without the program the command says so and fails with
`ExplorerUnavailable`. Planar needs it for nothing else.

The page asks the `planar` that started it, named in `PLANAR_EXPLORER_PLANAR`
when that is not already set, for `map --json` on the same home. As `map` does,
`explorer` refuses `--ledger`, `--directory` and `--database`: set
`PLANAR_HOME` for another home.

## For programs

Add `--json`. Every document of a registry command has `"version": 1`. Members
and error codes may be added without changing it; ignore what you do not know.
A change that removes or redefines a member raises it.

Exit codes are those of every command: 0 success, including "none" and
"nothing registered"; 1 a failure; 2 an invalid command line, which is also
what a `planar` without the registry answers to these commands. An empty
argument is an invalid command line.

A failure with `--json` prints a document on standard output, beside the line
`error: planar: CODE` on standard error:

```json
{"version":1,"error":"RepositoryHeld","held_by":{"id":"PRJ-1","name":"Game"},"path":"/work/app"}
```

`held_by` and `path` come with `RepositoryHeld` only.

| Code | When |
|---|---|
| `RepositoryHeld` | Another project holds the repository |
| `DuplicateRepository` | One project would hold a repository twice, or two under one name |
| `UnknownProject`, `UnknownRepository`, `UnknownWorkspace` | No such thing |
| `ProjectExists`, `WorkspaceExists` | The ID or name is taken |
| `InvalidProject` | An empty folder |
| `InvalidRepository` | An empty name or path, a name with `=`, or a path that is a file |
| `InvalidLink` | A `--requires` value that cannot be read, repeats a project or names itself |
| `InvalidUtf8` | A name, ID or path that is not UTF-8 |
| `LedgerNotAllowed` | A registry command was given a ledger |
| `InvalidPlanarHome` | The home cannot be told |
| `FileNotFound`, `NotDir` | `which` was given no directory |
| `Database` | SQLite failed, such as a database busy for 15 seconds |

The documents:

```text
which
  {"version":1,"directory":PATH,
   "project":null | {"id","name","folder","workspace":NAME|null},
   "repository":null | {"name","path"},
   "moved_from":null | PATH}

project list
  {"version":1,"registry":ID|null,"projects":[PROJECT]}

project tell, add, update, tell-links, repo set, repo forget
  {"version":1,"project":PROJECT}

project show
  {"version":1,"project":PROJECT,
   "items":[{"id":N,"status","title","next_step","repositories":[PATH]}]}

project forget
  {"version":1,"forgotten":ID}

every workspace command
  {"version":1,"workspaces":[{"name","projects":[{"id","name"}]}]}

map
  {"version":1,"registry":ID|null,
   "projects":[PROJECT + {"folder_present":BOOL,
                          "items":[{"id":N,"status","title","next_step",
                                    "repositories":[PATH]}],
                          "state":"ok"|"behind"|"broken"|"gone"}],
   "workspaces":[{"name","projects":[{"id","name"}]}],
   "links":[{"from":ID,"to":ID,"name":NAME|null,"known":BOOL,
             "versions_behind":N|null,"resolves":BOOL,
             "state":"broken"|"behind"|"unknown"|"current"}],
   "items":[{"id":N,"status","title","next_step","repositories":[PATH],
             "projects":[{"id","name"}]}]}

PROJECT
  {"id","name","folder","workspace":NAME|null,
   "repositories":[{"name","path","present":BOOL}],
   "requires":[{"project":ID,"name":NAME|null,"known":BOOL,
                "versions_behind":N|null,"resolves":BOOL}],
   "required_by":[{"project":ID,"name","versions_behind":N|null,"resolves":BOOL}]}
```

`name` is `""` for a project told none. `present` says whether the path is a
directory now. `registry` is a random ID made with the home's database, and
null while there is none: a program that keeps it can tell that the registry it
told before is gone or is another. `map` also gives a null `registry` on a
ledger no command has brought up to date.

The document of `map` is read at once: the registry and the items come from one
reading of the database. A project's `items` are those `project show` lists.
The top-level `items` are every item in flight, with `"projects":[]` and maybe
`"repositories":[]` for one that names no project. `workspaces` includes the
empty ones. A project's `state` is the first that holds of `gone` (its folder
or a repository is not there), `broken` and `behind` (a link of it is), else
`ok`. `links` is every requirement, `from` the project that has it, `to` the
required one: the broken ones first, then those behind, then `unknown` (behind
by an unknown number), then `current`. `name` and `known` are those of
`requires`. A `state` word may be added without changing the version.

Text output prints a name or path that has unprintable characters quoted and
escaped.

## Older releases

The registry is a migration of the ledger's schema, applied when a ledger is
opened, whether the home's or a named one; `map` leaves the file as it was. A release without the registry then
refuses the file as `UnknownMigration`. `planar migrate down`, run once by the
newer program, takes the registry's tables out again, with what they hold.
