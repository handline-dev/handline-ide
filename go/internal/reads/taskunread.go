package reads

import (
	"bytes"
	"encoding/json"
	"strconv"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// unreadSQL is the comments by others than the person (?2) above their marker (?3 is its prefix) or the floor (?1), whichever is higher.
const unreadSQL = "SELECT m.id, m.task_id, m.author, m.body, m.created_at FROM task_comments m " +
	"LEFT JOIN cursors c ON c.name = ?3 || m.task_id WHERE m.author != ?2 AND m.id > MAX(?1, COALESCE(c.row_id, 0)) "

type unread struct{ n, first, last int64 }

func (e *Env) seenFloor() int64 {
	v, ok := queryMeta(e, db.SeenFloorMeta)
	if !ok {
		return 0
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

func queryMeta(e *Env, name string) (string, bool) {
	r, err := queryOne(e.DB, "SELECT value FROM meta WHERE name = ?", name)
	if err != nil || r == nil {
		return "", false
	}
	return r.str("value"), true
}

// unreadBy counts the unread comments per task, leaving out those a person's view of the task does not show (tempTalk).
func (e *Env) unreadBy(where string, args ...any) (map[int64]unread, error) {
	rows, err := query(e.DB, unreadSQL+where+" ORDER BY m.id", append([]any{e.seenFloor(), e.person(), db.SeenPrefixOf(e.person())}, args...)...)
	if err != nil || len(rows) == 0 {
		return map[int64]unread{}, err
	}
	hide, err := loadTempTalk(e.DB)
	if err != nil {
		return nil, err
	}
	out := map[int64]unread{}
	for _, r := range rows {
		if hide.comment(r.i("id"), r.str("author"), r.str("body")) {
			continue
		}
		u := out[r.i("task_id")]
		if u.n == 0 {
			u.first = r.i("id")
		}
		u.n++
		u.last = max(u.last, r.i("created_at"))
		out[r.i("task_id")] = u
	}
	return out, nil
}

func (e *Env) unreadOf(tid int64) (unread, error) {
	all, err := e.unreadBy("AND m.task_id = ?4", tid)
	return all[tid], err
}

func (e *Env) unreadAll() (map[int64]unread, error) { return e.unreadBy("") }

// TaskEventFor is a tasks event as person reads it: its task's unread count is theirs, not the owner's it was logged with (stream
// Hub.Render). Any other event is nil, read as logged.
func (e *Env) TaskEventFor(person string, ev *stream.Event) *stream.Event {
	if ev.Topic != "tasks" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(ev.Data))
	dec.UseNumber()
	var task map[string]any
	if dec.Decode(&task) != nil {
		return nil
	}
	tid, ok := rpc.AsInt(task["id"])
	if !ok {
		return nil
	}
	u, err := e.For(person).unreadOf(tid)
	if err != nil {
		return nil
	}
	withUnread(task, u)
	data, err := json.Marshal(task)
	if err != nil {
		return nil
	}
	mine := *ev
	mine.Data = data
	return &mine
}

func withUnread(task map[string]any, u unread) {
	task["unread"] = u.n
	if u.n > 0 {
		task["first_unread"] = u.first
	} else {
		task["first_unread"] = nil
	}
}

func noUnread(task map[string]any) { withUnread(task, unread{}) }

// needsYouAndDrafts counts the open tasks the founder owns or that wait on them (Task.waiting.on is founder), and the open drafts.
func (e *Env) needsYouAndDrafts() (needs, drafts int, err error) {
	b, err := e.loadBoard()
	if err != nil {
		return 0, 0, err
	}
	open, err := query(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE "+openTask+" ORDER BY id")
	if err != nil {
		return 0, 0, err
	}
	var f *taskFacts // read on the first task that needs it, for every open task
	for _, t := range open {
		switch st := b.state(t); st {
		case "draft":
			drafts++
		case "queued", "doing":
			if actingOf(t) == e.person() && e.person() != actor.OwnerKey {
				if _, asked, err := e.personAsked(t.i("id"), e.person()); err != nil {
					return 0, 0, err
				} else if asked {
					needs++
				}
				continue
			}
			if e.person() != actor.OwnerKey {
				continue
			}
			if f == nil {
				if f, err = e.factsOf(open, false); err != nil {
					return 0, 0, err
				}
			}
			task, err := e.taskOf(t, st, b, f)
			if err != nil {
				return 0, 0, err
			}
			if w, ok := task["waiting"].(map[string]any); ok && w["on"] == "founder" {
				needs++
			}
		}
	}
	return needs, drafts, nil
}
