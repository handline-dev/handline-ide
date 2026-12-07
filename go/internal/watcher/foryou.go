package watcher

import (
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/addr"
)

// ForYou is the for_you topic: an item that joins the count of what waits on the founder (opened, or back from Later) and one that leaves
// it (answered anywhere, closed, withdrawn, deferred in the founder's prefs), each with the count after it; a rewritten question opens
// again. Any other change to what requests.view answers is one for_you.changed. The first look says nothing: the reads show what is there.
type ForYou struct {
	Reads *reads.Env
	seen  map[string]map[string]map[string]any // by person
	asked map[string]map[string]string         // by person: their question on each task item seen
	view  map[string]string                    // by person: reads.Env.RequestsViewKey
}

// ForYouSignature says how many deferrals, of every person, have run out their time: the database does not change then, so the watch would not look.
func ForYouSignature(q *sql.DB) string {
	people, err := db.People(q)
	if err != nil {
		return ""
	}
	n := 0
	for _, p := range people {
		later, err := prefs.LaterOf(q, p)
		if err != nil {
			return ""
		}
		for _, l := range later {
			if l.AfterTask == 0 && l.Over(time.Now(), nil) {
				n++
			}
		}
	}
	return fmt.Sprint(n)
}

func (*ForYou) Name() string { return "for_you" }

func (*ForYou) Tables() []string {
	return []string{"agent_state", "cursors", "events", "meta", "people", "prefs", "prompt_blocks", "requests", "task_blocks", "task_comments", "task_requests", "task_tags", "task_turns", "tasks"} // meta: the pause moves a task between doing and queued
}

// Scan looks at each person's items: an event of one is that person's alone (its Agent).
func (w *ForYou) Scan(_ *sql.DB, emit Emit) error {
	people, err := db.People(w.Reads.DB)
	if err != nil {
		return err
	}
	if w.seen == nil {
		w.seen, w.asked, w.view = map[string]map[string]map[string]any{}, map[string]map[string]string{}, map[string]string{}
	}
	for _, p := range people {
		if err := w.scan(p, emit); err != nil {
			return err
		}
	}
	return nil
}

func (w *ForYou) scan(person string, emit Emit) error {
	items, _, err := w.Reads.For(person).ForYou()
	if err != nil {
		return err
	}
	now := map[string]map[string]any{}
	for _, it := range items {
		if it["later"] == nil {
			now[fmt.Sprint(it["kind"], "\x00", it["id"])] = it
		}
	}
	asked := map[string]string{}
	for k, it := range now {
		if it["kind"] == "task" {
			var q string
			err := w.Reads.DB.QueryRow("SELECT "+db.TurnAskSQL("u")+" FROM task_turns u WHERE task_id = ? AND agent = ?", it["id"], person).Scan(&q)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			asked[k] = q
		}
	}
	view, err := w.Reads.For(person).RequestsViewKey(items)
	if err != nil {
		return err
	}
	before, askedBefore, viewBefore := w.seen[person], w.asked[person], w.view[person]
	_, looked := w.seen[person]
	w.seen[person], w.asked[person], w.view[person] = now, asked, view
	if !looked {
		return nil
	}
	var closed, opened []string
	for k := range before {
		if now[k] == nil {
			closed = append(closed, k)
		}
	}
	for k := range now {
		if before[k] == nil {
			opened = append(opened, k)
		}
	}
	sort.Strings(closed)
	sort.Strings(opened)
	count := len(before)
	for _, k := range closed {
		it := before[k]
		count--
		if _, err := emit(stream.Entry{Topic: "for_you", Type: "for_you.closed", Title: it["title"].(string), Agent: person,
			Data: map[string]any{"kind": it["kind"], "id": it["id"], "count": count}}); err != nil {
			return err
		}
	}
	for _, k := range opened {
		it := now[k]
		count++
		if _, err := emit(stream.Entry{Topic: "for_you", Type: "for_you.opened", Title: w.told(person, it, it["title"].(string)), Agent: person,
			Data: w.opened(person, it, count)}); err != nil {
			return err
		}
	}
	var reasked []string
	for k, q := range asked {
		if prev, ok := askedBefore[k]; ok && before[k] != nil && q != "" && q != prev {
			reasked = append(reasked, k)
		}
	}
	sort.Strings(reasked)
	for _, k := range reasked {
		if _, err := emit(stream.Entry{Topic: "for_you", Type: "for_you.opened", Title: w.told(person, now[k], asked[k]), Agent: person,
			Data: w.opened(person, now[k], count)}); err != nil {
			return err
		}
	}
	if len(closed)+len(opened)+len(reasked) == 0 && view != viewBefore {
		if _, err := emit(stream.Entry{Topic: "for_you", Type: "for_you.changed", Title: "requests changed", Agent: person, Data: map[string]any{}}); err != nil {
			return err
		}
	}
	return nil
}

// told is what a note of item it says to person: a task Ready for the founder leads with what changes for them, when its finish said;
// else text.
func (w *ForYou) told(person string, it map[string]any, text string) string {
	if it["kind"] == "task" {
		if tid, err := strconv.ParseInt(fmt.Sprint(it["id"]), 10, 64); err == nil {
			if r, err := db.TaskReview(w.Reads.DB, tid); err == nil && r != nil && r.Ready && r.Summary != "" {
				return w.said(person, r.Summary)
			}
		}
	}
	return w.said(person, text)
}

// said is text as person reads it: each <@key> written out as @ and the name they use. A push note has no directory to look it up in.
func (w *ForYou) said(person, text string) string { return addr.RenderFor(w.Reads.DB, person, text) }

// opened is a for_you.opened's data: the item, the count, and agent_name, the item's agent by the name person uses, when it has one.
func (w *ForYou) opened(person string, it map[string]any, count int) map[string]any {
	data := map[string]any{"item": it, "count": count}
	if key, _ := it["agent"].(string); key != "" {
		if n := addr.For(w.Reads.DB, person, key); n != key {
			data["agent_name"] = n
		}
	}
	return data
}
