-- The facts by key with every source. ?1 is a key or '' for all of them; ?2 is
-- 'drift' to keep only the keys whose sources do not all give one value.
WITH keyed AS (
    SELECT
        "key",
        count(DISTINCT value) > 1 AS drift
    FROM facts
    WHERE ?1 = '' OR "key" = ?1
    GROUP BY "key"
)

SELECT
    json_group_array(
        json_object(
            'key', keyed."key",
            'drift', json(iif(keyed.drift, 'true', 'false')),
            'sources', json((
                SELECT
                    json_group_array(
                        json_object(
                            'source', f.source,
                            'value', f.value,
                            'observed', json(iif(f.observed, 'true', 'false')),
                            'set', f.set_at
                        )
                        ORDER BY f.source
                    )
                FROM facts AS f
                WHERE f."key" = keyed."key"
            ))
        )
        ORDER BY keyed."key"
    )
FROM keyed
WHERE ?2 != 'drift' OR keyed.drift
