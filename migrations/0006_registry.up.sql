-- The registry of this machine's projects: what another program or a person
-- told the ledger about them. `registry` holds one random ID, so that a teller
-- can tell one registry from another.
CREATE TABLE IF NOT EXISTS registry (
    id TEXT NOT NULL
);

INSERT INTO registry (id)
SELECT lower(hex(randomblob(16)))
WHERE NOT EXISTS (SELECT 1 FROM registry);

CREATE TABLE IF NOT EXISTS workspaces (
    name TEXT PRIMARY KEY
);

CREATE TABLE IF NOT EXISTS projects (
    id TEXT PRIMARY KEY,
    folder TEXT NOT NULL,
    name TEXT NOT NULL,
    workspace TEXT REFERENCES workspaces (name)
    ON UPDATE CASCADE ON DELETE SET NULL
);

-- `clone` is the Git directory of the repository's clone. It, `directory` (the
-- file system's identity of `clone`), `origin` (a hash of the origin URL) and
-- `head` are the evidence by which a moved repository is recognised.
CREATE TABLE IF NOT EXISTS project_repositories (
    project TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    path TEXT NOT NULL UNIQUE,
    clone TEXT NOT NULL,
    directory TEXT NOT NULL,
    origin TEXT NOT NULL,
    head TEXT NOT NULL,
    PRIMARY KEY (project, name)
);

-- What a project requires. The required project need not be registered.
-- `behind` is null when unknown.
CREATE TABLE IF NOT EXISTS project_links (
    project TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    requires TEXT NOT NULL,
    behind INTEGER CHECK (behind >= 0),
    resolves INTEGER NOT NULL CHECK (resolves IN (0, 1)),
    PRIMARY KEY (project, requires)
);
