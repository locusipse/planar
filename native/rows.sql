WITH items AS (
    SELECT w.id,w.status,w.updated,json_patch(json_object(
      'id',w.id,'title',w.title,'status',w.status,'repos',json(w.repos),'prs',json(w.prs),
      'next_step',w.next_step,'created',w.created,'updated',w.updated,
      'links',(SELECT json_group_array(json_object('kind',kind,'target',target,'added',added) ORDER BY id)
               FROM links WHERE work_item_id=w.id)),
      json_object(
        'transferred_to',(SELECT destination FROM departures WHERE item=w.id),
        'claim',(SELECT json_object('item',item,'holder',holder,'generation',generation,'expires',expires)
                 FROM claims WHERE item=w.id AND holder IS NOT NULL AND expires>strftime('%FT%TZ','now')),
        'part_of',(SELECT json_object('home',home,'target',target) FROM parents WHERE item=w.id),
        'blocked_by',(SELECT CASE WHEN count(*)>0 THEN json_group_array(json_object('home',home,'target',target) ORDER BY home,target) END FROM edges WHERE item=w.id)
      )) AS doc FROM work_items w
), event_rows AS (
    SELECT id,time,actor,commit_hash,work_item_id,json_object('id',id,'time',time,'repo',repo,'branch',branch,
        'commit_hash',commit_hash,'actor',actor,'summary',summary,'work_item_id',work_item_id) AS doc FROM events
)
