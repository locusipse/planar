-- What each source says of a key. A key drifts when its sources disagree.
-- `observed` is 1 for a source that observes the thing itself and 0 for one
-- that declares it; `set_at` is when the source's current value was set.
CREATE TABLE IF NOT EXISTS facts (
    "key" TEXT NOT NULL,
    source TEXT NOT NULL,
    value TEXT NOT NULL,
    observed INTEGER NOT NULL CHECK (observed IN (0, 1)),
    set_at TEXT NOT NULL,
    PRIMARY KEY ("key", source)
);
