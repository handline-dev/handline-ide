package reads

import (
	"sort"
	"strconv"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// pendingRows is what waits on the founder: answer (their turn and the notes, in display order), later (the rows put off, each with its
// later, in the same order), comments, and the unread count per task.
type pendingRows struct {
	answer, later, comments []map[string]any
	unread                  map[int64]unread
	noted                   int
}

// requests.pending: what waits on the founder to act, by task, and the counts the bell and the sidebar badges show.
func (e *Env) requestsPending(_ *rpc.Conn, _ map[string]any) (any, error) {
	p, err := e.pending(true, nil)
	if err != nil {
		return nil, err
	}
	needs, drafts, err := e.needsYouAndDrafts()
	if err != nil {
		return nil, err
	}
	results, err := e.unseenResults(time.Now().Unix())
	if err != nil {
		return nil, err
	}
	return map[string]any{"answer": p.answer, "comments": p.comments,
		"counts": map[string]any{"answer": len(p.answer) - p.noted, "notes": p.noted, "comments": len(p.comments), "needs_you": needs, "drafts": drafts, "unseen_results": results}}, nil
}

// pending builds the rows from the for_you items (nil: read them); withComments builds the comments section too.
func (e *Env) pending(withComments bool, forYou []map[string]any) (*pendingRows, error) {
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
	inTurn := map[int64]bool{} // the tasks with a turn row, before the notes join
	for tid := range byTask {
		inTurn[tid] = true
	}
	// Notes (the bell's dot, not its count): comments that open with a person, unread on their task and in their author's chat, on a task no row above has.
	notes, err := query(e.DB, "SELECT m.id, m.task_id, m.author, m.body, m.created_at, t.title FROM task_comments m JOIN tasks t ON t.id = m.task_id "+
		"LEFT JOIN cursors c ON c.name = ?3 || m.task_id WHERE m.author != ?1 AND m.body LIKE '<@p%' AND m.id > MAX(?2, COALESCE(c.row_id, 0)) "+
		"AND COALESCE(t.discarded_by, '') = '' AND NOT EXISTS (SELECT 1 FROM requests r WHERE r.comment_id = m.id AND r.target = ?1 AND r.read_at IS NOT NULL) "+
		"AND COALESCE((SELECT r.ts FROM requests r JOIN cursors s ON r.id = s.row_id WHERE s.name = 'for_you_seen:' || m.author), 0) < m.created_at "+
		"ORDER BY m.id DESC", e.person(), e.seenFloor(), db.SeenPrefixOf(e.person()))
	if err != nil {
		return nil, err
	}
	hide, err := loadTempTalk(e.DB)
	if err != nil {
		return nil, err
	}
	for _, m := range notes {
		tid := m.i("task_id")
		if byTask[tid] != nil || !db.ToPerson(m.str("body")) || hide.comment(m.str("author"), m.str("body")) {
			continue
		}
		if addr.Lead(m.str("body")) != e.person() { // the person the comment opens with
			continue
		}
		out := pendingRow(tid, m.str("title"), "note", []int64{}, all[tid], ts(m["created_at"]))
		out["source"], out["id"], out["agent"], out["ask"] = "comment", strconv.FormatInt(m.i("id"), 10), m.str("author"), firstLine(withoutLead(m.str("body")))
		byTask[tid] = out
		answer = append(answer, out)
	}
	noted := 0
	for _, r := range answer {
		if r["kind"] == "note" {
			noted++
		}
	}
	later, _, err := e.turnRows(deferred, all, warningOf)
	if err != nil {
		return nil, err
	}
	kept := later[:0]
	for _, r := range later { // a task with a row in the turn is there whole; a note is news, not a row to put off
		if tid, ok := r["task"].(int64); r["kind"] != "note" && (!ok || !inTurn[tid]) {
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

	// Tasks the founder answers for that have comments they have not read, and are not already a question above.
	comments := []map[string]any{}
	for tid, u := range all {
		if !withComments || byTask[tid] != nil {
			continue
		}
		t, err := queryOne(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE id = ? AND COALESCE(discarded_by, '') = ''", tid)
		if err != nil || t == nil {
			if err != nil {
				return nil, err
			}
			continue
		}
		if who, err := e.askerOf(t); err != nil {
			return nil, err
		} else if who != e.person() && actingOf(t) != e.person() {
			continue
		}
		comments = append(comments, pendingRow(tid, t.str("title"), "comment", []int64{}, u, ts(u.last)))
	}
	sort.SliceStable(comments, func(i, j int) bool {
		if a, b := comments[i]["last_at"].(string), comments[j]["last_at"].(string); a != b {
			return a > b
		}
		return comments[i]["task"].(int64) > comments[j]["task"].(int64)
	})
	return &pendingRows{answer: answer, later: later, comments: comments, unread: all, noted: noted}, nil
}

func pendingRow(task any, title, kind string, items []int64, u unread, at any) map[string]any {
	out := map[string]any{"task": task, "title": title, "kind": kind, "items": items, "unread": u.n, "first_unread": nil, "last_at": at,
		"source": "", "id": "", "agent": nil, "ask": nil, "warning": nil, "holds": []int64{}}
	if u.n > 0 {
		out["first_unread"] = u.first
	}
	return out
}

// turnRows makes the rows of for_you items: one per task with something only the founder can act on, its strongest item named, and an
// item with no task as its own row. A row put off carries the item's later.
func (e *Env) turnRows(items []map[string]any, all map[int64]unread, warningOf map[string]founderWarning) ([]map[string]any, map[int64]map[string]any, error) {
	rank := map[string]int{"note": -1, "comment": 0, "run": 0, "warning": 1, "ask": 2, "decide": 3, "allow": 4}
	answer, byTask := []map[string]any{}, map[int64]map[string]any{}
	asked := map[int64]bool{} // tasks with the founder's turn on top
	for _, it := range items {
		kind, id := it["kind"].(string), it["id"].(string)
		ask := map[string]string{"allow": "allow", "decide": "decide", "review": "decide", "run": "run"}[it["asks"].(string)]
		var line, agent any
		agent = it["agent"]
		var warning map[string]any
		var tid int64
		switch kind {
		case "task":
			tid, _ = strconv.ParseInt(id, 10, 64)
		case "comment":
			line = it["title"]
			ask = "ask"
			if comment, _ := strconv.ParseInt(id, 10, 64); comment != 0 {
				if r, err := queryOne(e.DB, "SELECT task_id FROM task_comments WHERE id = ?", comment); err != nil {
					return nil, nil, err
				} else if r != nil {
					tid = r.i("task_id")
				}
			}
		case "machine":
			w := warningOf[id]
			tid, warning, ask = w.task, w.view, "warning"
			if tid != 0 && w.view["kind"] == "notice" { // news of a task: its holder or opener acts on it, not the founder
				ask = "note"
			}
			if tid != 0 { // the row's title is the task's, so the warning's words go here
				line = w.title
			}
		}
		var items []int64
		if tid != 0 {
			// a request the founder queued to themself asks them nothing
			open, err := query(e.DB, "SELECT r.id FROM task_requests l CROSS JOIN requests r ON l.request_id = r.id WHERE l.task_id = ? AND r.target = ? "+
				"AND r.requester != ? AND r.state = 'queued' AND r.kind != 'say' ORDER BY r.id", tid, e.person(), e.person())
			if err != nil {
				return nil, nil, err
			}
			for _, o := range open {
				items = append(items, o.i("id"))
			}
			turn, err := queryOne(e.DB, "SELECT agent, "+db.TurnAskSQL("u")+" AS ask, pushed_by FROM task_turns u WHERE task_id = ? ORDER BY pos DESC LIMIT 1", tid)
			if err != nil {
				return nil, nil, err
			}
			onTop := turn != nil && actor.IsPerson(turn.str("agent"))
			asked[tid] = asked[tid] || onTop
			// a task the founder owns with no turn and no request open on it is the Tasks page's Needs you, not their turn
			if len(items) == 0 && kind == "task" && !onTop && ask != "run" {
				continue
			}
			if onTop && kind == "task" {
				agent = turn.str("pushed_by")
				if a := turn.str("ask"); a != "" {
					line = a
				}
			}
			if prev := byTask[tid]; prev != nil {
				if rank[ask] > rank[prev["kind"].(string)] {
					prev["kind"], prev["source"], prev["id"], prev["agent"] = ask, kind, id, agent
				}
				if prev["ask"] == nil {
					prev["ask"] = line
				}
				if warning != nil {
					prev["warning"] = warning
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
			if len(items) == 0 {
				items = []int64{}
			}
			out = pendingRow(tid, title, ask, items, all[tid], it["since"])
			byTask[tid] = out
		} else {
			out = pendingRow(nil, it["title"].(string), ask, []int64{}, unread{}, it["since"])
		}
		out["source"], out["id"], out["agent"], out["ask"], out["warning"] = kind, id, agent, line, warning
		if l, put := it["later"]; put {
			out["later"] = l
		}
		if out["kind"] == "" {
			out["kind"] = "ask"
		}
		answer = append(answer, out)
	}
	for _, r := range answer { // a run row says only its turn's ask: no other item's words, a notice's included, are what Run starts
		if tid, _ := r["task"].(int64); r["kind"] == "run" && !asked[tid] {
			r["ask"] = nil
		}
	}
	return answer, byTask, nil
}

// orderRows sets each row's holds and sorts them: what holds other work up first, the longest wait first; then the rest, newest first.
func (e *Env) orderRows(rows []map[string]any, b *board) error {
	heldSince := map[int64]int64{} // by row task: when the first task behind it began to wait
	for _, r := range rows {
		tid, ok := r["task"].(int64)
		if !ok {
			continue
		}
		holds, since, err := e.holdsOf(tid, r["kind"] == "run", b)
		if err != nil {
			return err
		}
		r["holds"] = holds
		if len(holds) > 0 {
			heldSince[tid] = since
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		ti, _ := rows[i]["task"].(int64)
		tj, _ := rows[j]["task"].(int64)
		si, hi := heldSince[ti]
		sj, hj := heldSince[tj]
		if hi != hj {
			return hi
		}
		if hi && si != sj {
			return si < sj
		}
		return rows[i]["last_at"].(string) > rows[j]["last_at"].(string)
	})
	return nil
}
