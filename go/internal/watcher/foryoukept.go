package watcher

import (
	"encoding/json"

	"github.com/handline/handline/go/data/db"
)

type keptItem struct {
	Kind, ID, Title, Need, Notice string
	Task                          int64
}

type keptForYou struct {
	Items map[string]keptItem
	Asked map[string]string
}

func (w *ForYou) loadSeen(person string) error {
	value, found, err := db.Meta(w.Reads.DB, "for_you:seen:"+person)
	if err != nil || !found {
		return err
	}
	var kept keptForYou
	if err := json.Unmarshal([]byte(value), &kept); err != nil {
		return err
	}
	items := map[string]map[string]any{}
	for key, item := range kept.Items {
		items[key] = map[string]any{"kind": item.Kind, "id": item.ID, "title": item.Title, "need": item.Need,
			"task": item.Task, "kept_notice": item.Notice}
	}
	w.seen[person], w.asked[person] = items, kept.Asked
	return nil
}

func (w *ForYou) keepSeen(person string, items map[string]map[string]any, asked map[string]string) error {
	kept := keptForYou{Items: map[string]keptItem{}, Asked: asked}
	for key, item := range items {
		notice, _ := item["kept_notice"].(string)
		if notice == "" {
			var err error
			notice, err = w.Reads.For(person).NoticeID(item)
			if err != nil {
				return err
			}
		}
		kind, _ := item["kind"].(string)
		id, _ := item["id"].(string)
		title, _ := item["title"].(string)
		need, _ := item["need"].(string)
		task, _ := item["task"].(int64)
		kept.Items[key] = keptItem{Kind: kind, ID: id, Title: title, Need: need, Task: task, Notice: notice}
	}
	value, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	name := "for_you:seen:" + person
	old, found, err := db.Meta(w.Reads.DB, name)
	if err != nil || found && old == string(value) {
		return err
	}
	return db.SetMeta(w.Reads.DB, name, string(value))
}
