WITH active AS (
    SELECT w.* FROM work_items w LEFT JOIN departures d ON d.item=w.id
    WHERE d.item IS NULL AND w.status!='done'
), items AS (
    SELECT w.id,w.status,w.updated,json_patch(json_object(
      'id',w.id,'title',w.title,'status',w.status,'repos',json(w.repos),'prs',json(w.prs),
      'next_step',w.next_step,'created',w.created,'updated',w.updated,
      'links',(SELECT json_group_array(json_object('kind',kind,'target',target,'added',added) ORDER BY id)
               FROM links WHERE work_item_id=w.id)),
      json_object(
        'claim',(SELECT json_object('item',item,'holder',holder,'generation',generation,'expires',expires)
                 FROM claims WHERE item=w.id AND holder IS NOT NULL AND expires>strftime('%FT%TZ','now')),
        'part_of',(SELECT json_object('home',home,'target',target) FROM parents WHERE item=w.id),
        'blocked_by',(SELECT CASE WHEN count(*)>0 THEN json_group_array(json_object('home',home,'target',target) ORDER BY home,target) END FROM edges WHERE item=w.id)
      )) AS doc FROM active w
), event_rows AS (
    SELECT id,time,actor,commit_hash,json_object('id',id,'time',time,'repo',repo,'branch',branch,
        'commit_hash',commit_hash,'actor',actor,'summary',summary,'work_item_id',work_item_id) AS doc FROM events
)
SELECT json_object('at',strftime('%FT%TZ','now'),'database',?1,'pr_check',json('false'),
    'work_items',(SELECT json_group_array(json(doc) ORDER BY status,updated DESC,id) FROM items),
    'problems',(SELECT json_group_array(json_object('item',id,'kind','stale','detail',
      printf('unchanged for %d days (since %s)',(unixepoch()-unixepoch(updated))/86400,updated)) ORDER BY status,updated DESC,id)
      FROM items WHERE unixepoch()-unixepoch(updated)>=259200),
    'unclaimed_commits',(SELECT json_group_array(json(doc) ORDER BY time DESC,id DESC) FROM event_rows
      WHERE actor='unclaimed' AND length(commit_hash)>0 AND time>=strftime('%FT%TZ','now','-1 day')),
    'events',(SELECT json_group_array(json(doc)) FROM
      (SELECT doc FROM event_rows ORDER BY time DESC,id DESC LIMIT cast(?2 AS INTEGER))))
