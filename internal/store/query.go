package store

import (
	_ "embed"
	"strconv"
)

var (
	//go:embed sql/rows.sql
	rowsSQL string
	//go:embed sql/orient.sql
	orientSQL string
)

// List is the list document: the items still in play, or with all every item.
func (l *Ledger) List(all bool) (string, error) {
	scope := "active"
	if all {
		scope = "all"
	}
	return l.scalar(rowsSQL+"SELECT json_object('work_items',json_group_array(json(doc) ORDER BY id)) FROM items WHERE ?1='all' OR (status!='done' AND json_extract(doc,'$.transferred_to') IS NULL)", scope)
}

// History is the history document of one item, or with a nil item of all. With
// unattached it holds no items and only the events of none.
func (l *Ledger) History(item *int64, unattached bool) (string, error) {
	id, scope := "", ""
	if item != nil {
		id = strconv.FormatInt(*item, 10)
		found, err := l.found("SELECT id FROM work_items WHERE id=?1", id)
		if err != nil {
			return "", err
		}
		if !found {
			return "", ErrUnknownWorkItem
		}
	}
	if unattached {
		scope = "unattached"
	}
	return l.scalar(rowsSQL+"SELECT json_object('work_items',json((SELECT json_group_array(json(doc) ORDER BY id) FROM items WHERE ?2!='unattached' AND (?1='' OR id=?1))), "+
		"'events',json((SELECT json_group_array(json(doc) ORDER BY time DESC,id DESC) FROM event_rows WHERE (?1='' OR work_item_id=?1) AND (?2!='unattached' OR work_item_id IS NULL))))", id, scope)
}

// Orient is the orient document: the work in play, its problems, the unclaimed
// commits and the latest events. database names the ledger file.
func (l *Ledger) Orient(database string, events uint32) (string, error) {
	return l.scalar(rowsSQL+orientSQL, database, strconv.FormatUint(uint64(events), 10))
}
