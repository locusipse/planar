
SELECT json_object(
    'at', strftime('%FT%TZ', 'now'), 'database', ?1, 'pr_check', json('false'),
    'work_items',
    json((SELECT json_group_array(
        json(doc)
        ORDER BY status ASC, updated DESC, id ASC
    ) FROM items
    WHERE status != 'done' AND json_extract(doc, '$.transferred_to') IS NULL)),
    'problems', json((
        SELECT
            json_group_array(
                json_object(
                    'item', id, 'kind', 'stale', 'detail',
                    printf(
                        'unchanged for %d days (since %s)',
                        (unixepoch() - unixepoch(updated)) / 86400,
                        updated
                    )
                )
                ORDER BY status ASC, updated DESC, id ASC
            )
        FROM items
        WHERE
            status != 'done'
            AND json_extract(doc, '$.transferred_to') IS NULL
            AND unixepoch() - unixepoch(updated) >= 259200
    )),
    'unclaimed_commits', json((
        SELECT json_group_array(
            json(doc)
            ORDER BY time DESC, id DESC
        ) FROM event_rows
        WHERE
            actor = 'unclaimed'
            AND length(commit_hash) > 0
            AND time >= strftime('%FT%TZ', 'now', '-1 day')
    )),
    'events', json((
        SELECT json_group_array(json(doc)) FROM
            (
                SELECT doc FROM event_rows
                ORDER BY time DESC, id DESC LIMIT cast(?2 AS INTEGER)
            ) AS recent
    ))
)
