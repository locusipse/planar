CREATE TABLE IF NOT EXISTS work_items (
    id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'blocked', 'done')),
    repos TEXT NOT NULL,
    prs TEXT NOT NULL,
    next_step TEXT NOT NULL,
    created TEXT NOT NULL,
    updated TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS events (
    id INTEGER PRIMARY KEY,
    time TEXT NOT NULL,
    repo TEXT,
    branch TEXT,
    commit_hash TEXT,
    actor TEXT NOT NULL,
    summary TEXT NOT NULL,
    work_item_id INTEGER REFERENCES work_items (id),
    UNIQUE (repo, commit_hash)
);

CREATE TABLE IF NOT EXISTS links (
    id INTEGER PRIMARY KEY,
    work_item_id INTEGER NOT NULL REFERENCES work_items (id),
    kind TEXT NOT NULL,
    target TEXT NOT NULL,
    added TEXT NOT NULL,
    UNIQUE (work_item_id, target)
);

CREATE TABLE IF NOT EXISTS captured_commits (
    repo TEXT NOT NULL,
    commit_hash TEXT NOT NULL,
    branch TEXT,
    summary TEXT NOT NULL,
    time TEXT NOT NULL,
    PRIMARY KEY (repo, commit_hash)
);

PRAGMA application_id = 1347178066;
PRAGMA user_version = 2;
