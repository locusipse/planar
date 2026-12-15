-- The repositories the ledger scans for commits, and the branch heads their
-- previous scan saw. `scanned` is null until the first scan, which records
-- the heads as its starting point and no commits.
CREATE TABLE IF NOT EXISTS repositories (
    clone TEXT PRIMARY KEY,
    added TEXT NOT NULL,
    scanned TEXT
);

CREATE TABLE IF NOT EXISTS repository_heads (
    clone TEXT NOT NULL REFERENCES repositories (clone) ON DELETE CASCADE,
    branch TEXT NOT NULL,
    head TEXT NOT NULL,
    PRIMARY KEY (clone, branch)
);
