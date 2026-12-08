INSERT INTO events (id, time, repo, branch, commit_hash, actor, summary, work_item_id)
SELECT
    id,
    time,
    repo,
    branch,
    commit_hash,
    actor,
    summary,
    work_item_id
FROM old_workspace_events;

DROP TABLE old_workspace_events;
