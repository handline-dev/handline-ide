package reads

import (
	"fmt"
	"slices"
	"sort"

	"github.com/handline/handline/go/data/db"
)

// pendingRows is what waits on the founder: answer (their turn and the task news, in display order) and later (the rows put off, each with
// its later, the soonest back first).
type pendingRows struct {
	answer, later []map[string]any
}

// pending builds the rows from the for_you items (nil: read them).
func (e *Env) pending(forYou []map[string]any) (*pendingRows, error) {
	all, err := e.unreadAll()
	if err != nil {
		return nil, err
	}
	if forYou == nil {
		if forYou, _, err = e.ForYou(); err != nil {
			return nil, err
		}
	}
	warnings, err := e.founderWarnings()
	if err != nil {
		return nil, err
	}
	warningOf := map[string]founderWarning{}
	for _, w := range warnings {
		warningOf[w.id] = w
	}
	var now, deferred []map[string]any
	for _, it := range forYou {
		if _, put := it["later"]; put {
			deferred = append(deferred, it)
		} else {
			now = append(now, it)
		}
	}
	answer, byTask, err := e.turnRows(now, all, warningOf)
	if err != nil {
		return nil, err
	}
	later, _, err := e.turnRows(deferred, all, warningOf)
	if err != nil {
		return nil, err
	}
	kept := later[:0]
	for _, r := range later { // a task with a row in the turn is there whole; a note is news, not a row to put off
		if tid, ok := r["task"].(int64); r["kind"] != "note" && (!ok || byTask[tid] == nil) {
			kept = append(kept, r)
		}
	}
	later = kept
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	for _, rows := range [][]map[string]any{answer, later} {
		if err := e.orderRows(rows, b); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(later, func(i, j int) bool { return comesBack(later[i]) < comesBack(later[j]) })
	return &pendingRows{answer: answer, later: later}, nil
}

// comesBack orders the rows put off: the time one is back, after every time for one that waits for a task.
func comesBack(r map[string]any) string {
	if until, ok := r["later"].(map[string]any)["until"]; ok {
		return fmt.Sprint(until)
	}
	return "~"
}

func pendingRow(task any, title, kind string, items []int64, u unread, at any) map[string]any {
	out := map[string]any{"task": task, "title": title, "kind": kind, "items": items, "unread": u.n, "first_unread": nil, "last_at": at,
		"source": "", "id": "", "agent": nil, "ask": nil, "warning": nil, "holds": []int64{}}
	if u.n > 0 {
		out["first_unread"] = u.first
	}
	return out
}

// turnRows makes the rows of for_you items: one per task with something only the founder can act on, named by its strongest item
// (needRank) and that item's need, dated by its newest item, and an item with no task as its own row. A row put off carries the item's later.
func (e *Env) turnRows(items []map[string]any, all map[int64]unread, warningOf map[string]founderWarning) ([]map[string]any, map[int64]map[string]any, error) {
	answer, byTask := []map[string]any{}, map[int64]map[string]any{}
	for i := len(items) - 1; i >= 0; i-- { // oldest first, so a row's words come from its first ask
		it := items[i]
		kind, id, need := it["kind"].(string), it["id"].(string), it["need"].(string)
		ask := needKind[need]
		tid, _ := it["task"].(int64)
		var line any
		agent := it["agent"]
		var warning, page map[string]any
		switch kind {
		case "comment":
			line = it["title"]
		case "machine":
			w := warningOf[id]
			warning = w.view
			if tid != 0 { // the row's title is the task's, so the warning's words go here
				line = w.title
			}
		}
		if kind == KindMacAsk || need == NeedRunning { // a row of its own: what macOS asks for, or a run that runs, which asks nothing
			out, err := e.ownRow(it, ask)
			if err != nil {
				return nil, nil, err
			}
			answer = append(answer, out)
			continue
		}
		var requests []int64
		if tid != 0 {
			asked, err := e.asksOn([]int64{tid}, e.person())
			if err != nil {
				return nil, nil, err
			}
			if a := asked[tid]; a != nil {
				requests = a.requests
				if a.turn && kind == "task" {
					turn, err := queryOne(e.DB, "SELECT "+db.TurnAskSQL("u")+" AS ask, pushed_by, "+
						"(SELECT page FROM task_comments WHERE id = u.comment) AS page FROM task_turns u WHERE task_id = ? ORDER BY pos DESC LIMIT 1", tid)
					if err != nil {
						return nil, nil, err
					}
					agent = turn.str("pushed_by")
					if turn.set("page") {
						page = map[string]any{"agent": turn.str("page"), "source": "browser"}
					}
					l, err := e.readyLed(tid, turn.str("ask"))
					if err != nil {
						return nil, nil, err
					}
					if l != "" {
						line = l
					}
				}
			}
			if prev := byTask[tid]; prev != nil {
				prev["last_at"] = it["since"] // the newest item's start: the row's place and age
				if needRank[need] > needRank[prev["need"].(string)] {
					prev["kind"], prev["need"], prev["source"], prev["id"], prev["agent"] = ask, need, kind, id, agent
				}
				if prev["ask"] == nil {
					prev["ask"] = line
				}
				if warning != nil {
					prev["warning"] = warning
				}
				if page != nil {
					prev["page"] = page
				}
				continue
			}
		}
		var out map[string]any
		if tid != 0 {
			t, err := queryOne(e.DB, "SELECT title FROM tasks WHERE id = ?", tid)
			if err != nil {
				return nil, nil, err
			}
			title := it["title"].(string)
			if t != nil {
				title = t.str("title")
			}
			if len(requests) == 0 {
				requests = []int64{}
			}
			out = pendingRow(tid, title, ask, requests, all[tid], it["since"])
			byTask[tid] = out
		} else {
			out = pendingRow(nil, it["title"].(string), ask, []int64{}, unread{}, it["since"])
		}
		out["need"], out["source"], out["id"], out["agent"], out["ask"], out["warning"] = need, kind, id, agent, line, warning
		if p := it["prompt"]; p != nil {
			out["prompt"] = p
		}
		if device := it["offline_device"]; device != nil {
			out["offline_device"] = device
		}
		if page != nil {
			out["page"] = page
		}
		if l, put := it["later"]; put {
			out["later"] = l
		}
		answer = append(answer, out)
	}
	slices.Reverse(answer) // newest first by each row's oldest item, which breaks a tie in orderRows
	return answer, byTask, nil
}

// ownRow is the row of item it, a macOS ask or a run that runs, which is a row of its own beside its task's: a run's has its task's title.
func (e *Env) ownRow(it map[string]any, kind string) (map[string]any, error) {
	title := it["title"].(string)
	if tid, _ := it["task"].(int64); tid != 0 && it["need"] == NeedRunning {
		t, err := queryOne(e.DB, "SELECT title FROM tasks WHERE id = ?", tid)
		if err != nil {
			return nil, err
		}
		if t != nil {
			title = t.str("title")
		}
	}
	out := pendingRow(it["task"], title, kind, []int64{}, unread{}, it["since"])
	out["need"], out["source"], out["id"], out["agent"] = it["need"], it["kind"], it["id"], it["agent"]
	if m := it["macos"]; m != nil {
		out["macos"] = m
	}
	return out, nil
}

// readyLed is ask, led by what changes for the founder when task tid is Ready with a summary.
func (e *Env) readyLed(tid int64, ask string) (string, error) {
	r, err := db.TaskReview(e.DB, tid)
	if err != nil || r == nil || !r.Ready || r.Summary == "" {
		return ask, err
	}
	if ask == "" {
		return r.Summary, nil
	}
	return r.Summary + "\n\n" + ask, nil
}

// orderRows sets each row's holds and sorts the rows newest first, by when each row's turn began (last_at).
func (e *Env) orderRows(rows []map[string]any, b *board) error {
	for _, r := range rows {
		tid, ok := r["task"].(int64)
		if !ok {
			continue
		}
		holds, err := e.holdsOf(tid, b)
		if err != nil {
			return err
		}
		r["holds"] = holds
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i]["last_at"].(string) > rows[j]["last_at"].(string)
	})
	return nil
}
