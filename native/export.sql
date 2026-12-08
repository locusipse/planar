SELECT json_patch(json_object(
    'schema_version', 1, 'exported', strftime('%FT%TZ', 'now'),
    'work_items',
    (SELECT json_group_array(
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
    ) FROM work_items),
    'events',
    (SELECT json_group_array(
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
    ) FROM events),
    'links',
    (SELECT json_group_array(
        json_object(
            'id', id, 'work_item_id', work_item_id, 'kind', kind, 'target', target, 'added', added
        )
        ORDER BY id
    ) FROM links),
    'claims',
    (SELECT json_group_array(
        json_object('item', item, 'generation', generation, 'holder', holder, 'expires', expires)
        ORDER BY item
    ) FROM claims),
    'edges',
    (SELECT json_group_array(
        json_object('item', item, 'home', home, 'target', target)
        ORDER BY item, home, target
    ) FROM edges),
    'parents',
    (SELECT json_group_array(
        json_object('item', item, 'home', home, 'target', target)
        ORDER BY item
    ) FROM parents),
    'departures',
    (SELECT json_group_array(
        json_object('item', item, 'destination', destination, 'packet', packet)
        ORDER BY item
    ) FROM departures),
    'arrivals',
    (SELECT json_group_array(
        json_object('receipt', receipt, 'item', item, 'digest', digest)
        ORDER BY item
    ) FROM arrivals)
), json_object('home', (
    SELECT value FROM settings
    WHERE key = 'home'
)))
