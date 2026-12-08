CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS work_items (
    id INTEGER PRIMARY KEY, title TEXT NOT NULL, status TEXT NOT NULL
        CHECK(status IN ('active','blocked','done')), repos TEXT NOT NULL,
    prs TEXT NOT NULL, next_step TEXT NOT NULL, created TEXT NOT NULL, updated TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
    id INTEGER PRIMARY KEY, time TEXT NOT NULL, repo TEXT, branch TEXT, commit_hash TEXT,
    actor TEXT NOT NULL, summary TEXT NOT NULL, work_item_id INTEGER REFERENCES work_items(id),
    UNIQUE(repo, commit_hash)
);
CREATE TABLE IF NOT EXISTS links (
    id INTEGER PRIMARY KEY, work_item_id INTEGER NOT NULL REFERENCES work_items(id),
    kind TEXT NOT NULL, target TEXT NOT NULL, added TEXT NOT NULL, UNIQUE(work_item_id,target)
);

CREATE TABLE IF NOT EXISTS claims (
    item INTEGER PRIMARY KEY REFERENCES work_items(id), generation INTEGER NOT NULL,
    holder TEXT, expires TEXT
);
CREATE TABLE IF NOT EXISTS edges (
    item INTEGER NOT NULL REFERENCES work_items(id),
    home TEXT NOT NULL, target INTEGER NOT NULL CHECK(target > 0),
    PRIMARY KEY(item,home,target)
);
CREATE TABLE IF NOT EXISTS parents (
    item INTEGER PRIMARY KEY REFERENCES work_items(id), home TEXT NOT NULL,
    target INTEGER NOT NULL CHECK(target > 0)
);
CREATE TABLE IF NOT EXISTS departures (
    item INTEGER PRIMARY KEY REFERENCES work_items(id), destination TEXT NOT NULL, packet TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS arrivals (
    receipt TEXT PRIMARY KEY, item INTEGER NOT NULL REFERENCES work_items(id), digest TEXT NOT NULL
);
