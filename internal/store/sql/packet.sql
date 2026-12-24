SELECT
    json_patch(json_object(
        'version', 1, 'receipt', :receipt, 'source', :source,
        'destination', :destination,
        'generation', coalesce((
            SELECT c.generation FROM claims AS c
            WHERE c.item = w.id
        ), 0),
        'work_item', json_object(
            'id', w.id, 'title', w.title, 'status', w.status,
            'repos', w.repos, 'prs', w.prs, 'next_step', w.next_step,
            'created', w.created, 'updated', w.updated
        ),
        'links', json((SELECT json_group_array(json_object(
            'kind', l.kind, 'target', l.target, 'added', l.added
        )
        ORDER BY l.id) FROM links AS l
        WHERE l.work_item_id = w.id)),
        'events', json((SELECT json_group_array(json_object(
            'time', e.time, 'actor', e.actor, 'summary', e.summary,
            'repo', e.repo, 'branch', e.branch, 'commit_hash', e.commit_hash
        )
        ORDER BY e.id) FROM events AS e
        WHERE e.work_item_id = w.id)),
        'dependencies', json((SELECT json_group_array(json_object(
            'home', coalesce(nullif(d.home, ''), :source), 'target', d.target
        )
        ORDER BY d.home, d.target) FROM edges AS d
        WHERE d.item = w.id))
    ), coalesce(json((
        SELECT
            json_object(
                'parent',
                json_object('home', coalesce(nullif(p.home, ''), :source), 'target', p.target)
            )
        FROM parents AS p
        WHERE p.item = w.id
    )), '{}'))
FROM work_items AS w
WHERE w.id = :item;
