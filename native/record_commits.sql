-- Record the commits of ?1 (a JSON array) that the ledger has not seen in the
-- clone ?2, its worktrees or under the same repository path, oldest first.
INSERT INTO events (time, repo, branch, commit_hash, actor, summary)
SELECT
    strftime('%FT%TZ', j.value ->> 'time', 'unixepoch') AS time,
    j.value ->> 'repo' AS repo,
    j.value ->> 'branch' AS branch,
    j.value ->> 'hash' AS commit_hash,
    'unclaimed' AS actor,
    j.value ->> 'subject' AS summary
FROM json_each(?1) AS j
WHERE
    NOT EXISTS (
        SELECT 1 FROM events AS e
        WHERE
            e.commit_hash = j.value ->> 'hash'
            AND (
                e.repo = ?2
                OR e.repo = j.value ->> 'repo'
                OR e.repo IN (
                    SELECT c.path FROM clones AS c
                    WHERE c.clone = ?2
                )
            )
    )
ORDER BY j.key
ON CONFLICT (repo, commit_hash) DO NOTHING
