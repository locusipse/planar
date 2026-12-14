-- The clone each recorded commit's worktree belongs to, so a commit made in a
-- worktree can be attributed from its clone, or after the worktree is gone.
CREATE TABLE IF NOT EXISTS clones (
    path TEXT PRIMARY KEY,
    clone TEXT NOT NULL
);
