WITH items AS (
    SELECT
        w.id,
        w.status,
        w.updated,
        json_patch(json_object(
            'id',
            w.id,
            'title',
            w.title,
            'status',
            w.status,
            'repos',
            json(w.repos),
            'prs',
            json(w.prs),
            'next_step', w.next_step, 'created', w.created, 'updated', w.updated,
            'links', json((
                SELECT
                    json_group_array(
                        json_object(
                            'kind', links.kind, 'target', links.target, 'added', links.added
                        )
                        ORDER BY links.id
                    )
                FROM links
                WHERE links.work_item_id = w.id
            ))
        ),
        json_object(
            'transferred_to', (
                SELECT departures.destination FROM departures
                WHERE departures.item = w.id
            ),
            'claim', json((
                SELECT
                    json_object(
                        'item', claims.item,
                        'holder', claims.holder,
                        'generation', claims.generation,
                        'expires', claims.expires
                    )
                FROM claims
                WHERE
                    claims.item = w.id
                    AND claims.holder IS NOT NULL
                    AND claims.expires > strftime('%FT%TZ', 'now')
            )),
            'part_of',
            json((
                SELECT json_object('home', parents.home, 'target', parents.target) FROM parents
                WHERE parents.item = w.id
            )),
            'blocked_by',
            json((SELECT CASE WHEN count(*) > 0 THEN json_group_array(
                json_object('home', edges.home, 'target', edges.target)
                ORDER BY edges.home, edges.target
            ) END FROM edges
            WHERE edges.item = w.id))
        )) AS doc
    FROM work_items AS w
),

event_rows AS (
    SELECT
        id,
        time,
        actor,
        commit_hash,
        work_item_id,
        json_object(
            'id', id, 'time', time, 'repo', repo, 'branch', branch,
            'commit_hash',
            commit_hash,
            'actor',
            actor,
            'summary',
            summary,
            'work_item_id',
            work_item_id
        ) AS doc
    FROM events
)
