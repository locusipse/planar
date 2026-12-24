SELECT json_patch(json_object(
    'schema_version', 1, 'exported', strftime('%FT%TZ', 'now'),
    'work_items',
    json((SELECT json_group_array(
        json_object(
            'id',
            id,
            'title',
            title,
            'status',
            status,
            'repos',
            repos,
            'prs',
            prs,
            'next_step',
            next_step,
            'created',
            created,
            'updated',
            updated
        )
        ORDER BY id
    ) FROM work_items)),
    'events',
    json((SELECT json_group_array(
        json_object(
            'id',
            id,
            'time',
            time,
            'repo',
            repo,
            'branch',
            branch,
            'commit_hash',
            commit_hash,
            'actor',
            actor,
            'summary',
            summary,
            'work_item_id',
            work_item_id
        )
        ORDER BY id
    ) FROM events)),
    'links',
    json((SELECT json_group_array(
        json_object(
            'id', id, 'work_item_id', work_item_id, 'kind', kind, 'target', target, 'added', added
        )
        ORDER BY id
    ) FROM links)),
    'claims',
    json((SELECT json_group_array(
        json_object('item', item, 'generation', generation, 'holder', holder, 'expires', expires)
        ORDER BY item
    ) FROM claims)),
    'edges',
    json((SELECT json_group_array(
        json_object('item', item, 'home', home, 'target', target)
        ORDER BY item, home, target
    ) FROM edges)),
    'parents',
    json((SELECT json_group_array(
        json_object('item', item, 'home', home, 'target', target)
        ORDER BY item
    ) FROM parents)),
    'departures',
    json((SELECT json_group_array(
        json_object('item', item, 'destination', destination, 'packet', packet)
        ORDER BY item
    ) FROM departures)),
    'arrivals',
    json((SELECT json_group_array(
        json_object('receipt', receipt, 'item', item, 'digest', digest)
        ORDER BY item
    ) FROM arrivals))
), json_object('home', (
    SELECT value FROM settings
    WHERE key = 'home'
)))
