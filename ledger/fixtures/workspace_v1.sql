CREATE TABLE work_items (
  id          INTEGER PRIMARY KEY,
  title       TEXT NOT NULL,
  status      TEXT NOT NULL CHECK (status IN ('active', 'blocked', 'done')),
  repos       TEXT NOT NULL DEFAULT '[]',   -- JSON list of repository paths
  prs         TEXT NOT NULL DEFAULT '[]',   -- JSON list of pull request URLs
  next_step   TEXT NOT NULL DEFAULT '',
  created     TEXT NOT NULL,
  updated     TEXT NOT NULL
);
CREATE TABLE events (
  id           INTEGER PRIMARY KEY,
  time         TEXT NOT NULL,
  repo         TEXT,
  branch       TEXT,
  commit_hash  TEXT,
  actor        TEXT NOT NULL CHECK (actor IN ('claude', 'codex', 'human', 'unclaimed')),
  summary      TEXT NOT NULL,
  work_item_id INTEGER REFERENCES work_items(id)
);
CREATE UNIQUE INDEX events_commit ON events(repo, commit_hash) WHERE commit_hash IS NOT NULL;
CREATE TABLE links (
  id           INTEGER PRIMARY KEY,
  work_item_id INTEGER NOT NULL REFERENCES work_items(id),
  kind         TEXT NOT NULL CHECK (kind IN ('adr', 'doc', 'inbox', 'pr', 'other')),
  target       TEXT NOT NULL,
  added        TEXT NOT NULL,
  UNIQUE (work_item_id, target)
);
