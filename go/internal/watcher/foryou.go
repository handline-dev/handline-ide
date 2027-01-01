package watcher

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/addr"
)

// ForYou is the for_you topic: an item that joins the count of what waits on the founder (opened, or back from Later) and one that leaves
// it (answered anywhere, closed, withdrawn, deferred in the founder's prefs), each with the count after it; a rewritten question opens
// again. An item that opens carries its notice, and one that closes withdraws its notice's id unless an open item still holds it. Any
// other change to what requests.view shows is one for_you.changed. The last event of a change of it carries what changed in its
// answer (requestsChange), so a client patches it instead of reading it again. The first
// look says nothing: the reads show what is there.
type ForYou struct {
	Reads *reads.Env
	// OfflineKnown says whether an offline item can be judged after a restart; nil means it can.
	OfflineKnown func(node string) bool
	seen         map[string]map[string]map[string]any // by person
	asked        map[string]map[string]string         // by person: their question on each task item seen
	view         map[string]string                    // by person: reads.Env.RequestsViewKey
	sent         map[string]map[string]any            // by person: the answer the last RequestsChange led to
	snap         reads.Snapshot                       // one scan of a person reads from one moment of the board
	// betweenReads is a test hook: it runs after the items are read and before the view is.
	betweenReads func()
	pending      bool
}

// Pending asks for another scan when the first look found an untold offline spell.
func (w *ForYou) Pending() bool { return w.pending }

func (w *ForYou) offlineMark(person string, it map[string]any) (string, string, bool, error) {
	if it["kind"] != "offline_device" {
		return "", "", false, nil
	}
	node, seen, ok := strings.Cut(fmt.Sprint(it["id"]), "@")
	if !ok {
		return "", "", false, fmt.Errorf("invalid offline device id")
	}
	key := "offline_told:" + person + ":" + node
	mark, _, err := db.Meta(w.Reads.DB, key)
	return key, seen, mark == seen, err
}

// ForYouSignature says how many deferrals, of every person, have run out their time and how many dated asks' days have come: the database
// does not change then, so the watch would not look.
func ForYouSignature(q *sql.DB) string {
	people, err := db.People(q)
	if err != nil {
		return ""
	}
	now := time.Now().Unix()
	n, err := db.TurnDaysCome(q, now)
	if err != nil {
		return ""
	}
	for _, p := range people {
		later, err := prefs.LaterOf(q, p)
		if err != nil {
			return ""
		}
		for _, l := range later {
			if until, ok := l.UntilUnix(); ok && until <= now {
				n++
			}
		}
	}
	return fmt.Sprint(n)
}

func (*ForYou) Name() string { return "for_you" }

// Spacing: each run recomputes the whole view (Spaced).
func (*ForYou) Spacing() time.Duration { return HeavySpacing }

func (*ForYou) Tables() []string {
	return []string{"agents", "agent_state", "agent_view", "nodes", "workspaces", "cursors", "events", "github_connections", "macos_ask_items", "macos_asks", "meta", "people", "prefs", "prompt_blocks", "requests", "slow_spells", "task_blocks", "task_comments", "task_requests", "task_tags", "task_turns", "tasks"} // meta: the pause moves a task between doing and queued
}

// Scan looks at each person's items: an event of one is that person's alone (its Agent).
func (w *ForYou) Scan(_ *sql.DB, emit Emit) error {
	w.pending = false
	people, err := db.People(w.Reads.DB)
	if err != nil {
		return err
	}
	if w.seen == nil {
		w.seen, w.asked, w.view, w.sent = map[string]map[string]map[string]any{}, map[string]map[string]string{}, map[string]string{}, map[string]map[string]any{}
	}
	moved := false
	for _, p := range people {
		if _, looked := w.seen[p]; !looked {
			if err := w.loadSeen(p); err != nil {
				return err
			}
		}
		m, err := w.scan(p, emit)
		if err != nil {
			return err
		}
		moved = moved || m
	}
	if moved { // people.list counts the tasks that wait between two people from these items
		_, err := emit(stream.Entry{Topic: "people", Type: "people.changed", Data: map[string]any{}})
		return err
	}
	return nil
}

// scan tells person's changes, and says whether a task came to wait on them or stopped.
func (w *ForYou) scan(person string, emit Emit) (bool, error) {
	var items []map[string]any
	var now map[string]map[string]any
	var asked map[string]string
	var view string
	var reqs map[string]any
	var at int64
	// the view key and the requests it leads to come from the same moment as the items, and the change says which moment: a client
	// whose read began after it is not laid over by a change that is older than its answer
	err := w.snap.Read(w.Reads.DB, func(q *sql.DB, cursor int64) error {
		at = cursor
		r := *w.Reads
		r.DB = q
		env := r.For(person)
		var err error
		if items, _, err = env.ForYou(); err != nil {
			return err
		}
		now = map[string]map[string]any{}
		for _, it := range items {
			if it["later"] == nil {
				now[fmt.Sprint(it["kind"], "\x00", it["id"])] = it
			}
		}
		asked = map[string]string{}
		for k, it := range now {
			if it["kind"] == "task" {
				var q string
				err := r.DB.QueryRowContext(context.Background(), string("SELECT "+db.TurnAskSQL("u")+" FROM task_turns u WHERE task_id = ? AND agent = ?"), it["id"], person).Scan(&q)
				if err != nil && err != sql.ErrNoRows {
					return err
				}
				asked[k] = q
			}
		}
		if w.betweenReads != nil {
			w.betweenReads()
		}
		if view, err = env.RequestsViewKey(items); err != nil {
			return err
		}
		if _, looked := w.seen[person]; looked && view != w.view[person] {
			reqs, err = env.RequestsNow(items)
		}
		return err
	})
	if err != nil {
		return false, err
	}
	before, askedBefore, viewBefore := w.seen[person], w.asked[person], w.view[person]
	if _, looked := w.seen[person]; !looked {
		for key, item := range now {
			_, _, told, err := w.offlineMark(person, item)
			if err != nil {
				return false, err
			}
			if item["kind"] == "offline_device" && !told {
				delete(now, key)
				w.pending = true
			}
		}
		w.seen[person], w.asked[person], w.view[person] = now, asked, view
		return false, w.keepSeen(person, now, asked)
	}
	deferred := map[string]map[string]any{}
	before = maps.Clone(before)
	for key, item := range before {
		if item["kind"] != "offline_device" || item["kept_notice"] == nil || now[key] != nil || w.OfflineKnown == nil {
			continue
		}
		node, _, valid := strings.Cut(fmt.Sprint(item["id"]), "@")
		if valid && !w.OfflineKnown(node) {
			deferred[key] = item
			delete(before, key)
			w.pending = true
		}
	}
	if viewBefore == "" {
		viewBefore = view
	}
	// every event is made before the state moves on: a read that fails leaves the next scan to tell them all
	told, err := w.changes(person, before, now, askedBefore, asked)
	if err != nil {
		return false, err
	}
	if view != viewBefore {
		if len(told) == 0 {
			told = append(told, stream.Entry{Topic: "for_you", Type: "for_you.changed", Title: "requests changed", Agent: person, Data: map[string]any{}})
		}
		change := requestsChange(w.sent[person], reqs)
		if at > 0 { // no cursor (an in-memory board): the client falls back to the entry's own
			change["at"] = at
		}
		told[len(told)-1].Data.(map[string]any)["requests"] = change
		w.sent[person] = reqs
	}
	for _, e := range told {
		if _, err := emit(e); err != nil {
			delete(w.sent, person) // a change no client was sent is not one to start from: the next carries every row
			for key, item := range now {
				if item["kind"] != "offline_device" {
					continue
				}
				_, _, marked, markErr := w.offlineMark(person, item)
				if markErr != nil || !marked {
					delete(w.seen[person], key)
					w.pending = true
				}
			}
			return false, err
		}
		if err := w.markOpenedOffline(person, e); err != nil {
			return false, err
		}
	}
	kept := maps.Clone(now)
	maps.Copy(kept, deferred)
	if err := w.keepSeen(person, kept, asked); err != nil {
		return false, err
	}
	w.seen[person], w.asked[person], w.view[person] = kept, asked, view
	return tasksMoved(before, now), nil
}

func (w *ForYou) markOpenedOffline(person string, e stream.Entry) error {
	data, ok := e.Data.(map[string]any)
	if !ok || e.Type != "for_you.opened" {
		return nil
	}
	item, ok := data["item"].(map[string]any)
	if !ok || item["kind"] != "offline_device" {
		return nil
	}
	key, seen, _, err := w.offlineMark(person, item)
	if err != nil {
		return err
	}
	if err := db.SetMeta(w.Reads.DB, key, seen); err != nil {
		delete(w.seen[person], fmt.Sprint(item["kind"], "\x00", item["id"]))
		w.pending = true
		return err
	}
	return nil
}

// tasksMoved is whether the tasks that wait on the person (reads.WaitsOn) differ between items before and now.
func tasksMoved(before, now map[string]map[string]any) bool {
	waiting := func(items map[string]map[string]any) map[int64]bool {
		out := map[int64]bool{}
		for _, it := range items {
			if task, waits := reads.WaitsOn(it); waits {
				out[task] = true
			}
		}
		return out
	}
	return !maps.Equal(waiting(before), waiting(now))
}

// changes is the for_you events of person's items going from before to now: each closed, each opened, and each task whose question
// was rewritten.
func (w *ForYou) changes(person string, before, now map[string]map[string]any, askedBefore, asked map[string]string) ([]stream.Entry, error) {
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
	r := w.Reads.For(person)
	var out []stream.Entry
	cur := maps.Clone(before) // the items as each event leaves them, which its count is of
	var held map[string]bool  // the notice ids of the items still open
	if len(closed) > 0 {
		var err error
		if held, err = w.noticeIDs(person, now); err != nil {
			return nil, err
		}
	}
	for _, k := range closed {
		it := before[k]
		delete(cur, k)
		data := map[string]any{"kind": it["kind"], "id": it["id"], "count": countOf(cur)}
		id, _ := it["kept_notice"].(string)
		if id == "" {
			var err error
			id, err = r.NoticeID(it)
			if err != nil {
				return nil, err
			}
		}
		stands, err := r.DoneStands(id)
		if err != nil {
			return nil, err
		}
		if !held[id] && !stands {
			data["withdraw"] = id
		}
		out = append(out, stream.Entry{Topic: "for_you", Type: "for_you.closed", Title: it["title"].(string), Agent: person, Data: data})
	}
	for _, k := range opened {
		it := now[k]
		cur[k] = it
		data, err := w.opened(person, it, countOf(cur))
		if err != nil {
			return nil, err
		}
		out = append(out, stream.Entry{Topic: "for_you", Type: "for_you.opened", Title: w.told(person, it, it["title"].(string)), Agent: person, Data: data})
	}
	var reasked []string
	for k, q := range asked {
		if prev, ok := askedBefore[k]; ok && before[k] != nil && q != "" && q != prev {
			reasked = append(reasked, k)
		}
	}
	sort.Strings(reasked)
	for _, k := range reasked {
		data, err := w.opened(person, now[k], countOf(cur))
		if err != nil {
			return nil, err
		}
		out = append(out, stream.Entry{Topic: "for_you", Type: "for_you.opened", Title: w.told(person, now[k], asked[k]), Agent: person, Data: data})
	}
	return out, nil
}

// countOf is the count every badge shows for items (reads.TurnCount).
func countOf(items map[string]map[string]any) int {
	return reads.TurnCount(slices.Collect(maps.Values(items)))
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

// opened is a for_you.opened's data: the item, the count, agent_name, the item's agent by the name person uses, when it has one, and
// the item's notice unless its kind is switched off.
func (w *ForYou) opened(person string, it map[string]any, count int) (map[string]any, error) {
	data := map[string]any{"item": it, "count": count}
	if it["kind"] == "offline_device" {
		_, _, told, err := w.offlineMark(person, it)
		if err != nil {
			return nil, err
		}
		if told {
			return data, nil
		}
	}
	if key, _ := it["agent"].(string); key != "" {
		if n := addr.For(w.Reads.DB, person, key); n != key {
			data["agent_name"] = n
		}
	}
	n, err := w.Reads.For(person).Notice(it)
	if n != nil {
		data["notice"] = n
	}
	return data, err
}

// noticeIDs is the notice id of each of items.
func (w *ForYou) noticeIDs(person string, items map[string]map[string]any) (map[string]bool, error) {
	out := map[string]bool{}
	for _, it := range items {
		id, err := w.Reads.For(person).NoticeID(it)
		if err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, nil
}
