package reads

import (
	"strconv"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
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
	hide, err := e.tempTalk()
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

// personalTaskKeys are a Task's fields that differ by the person reading it: their unread comments, their decision, and whether it waits
// on them, which its status follows.
var personalTaskKeys = []string{"unread", "first_unread", "decided", "waiting", "status"}

// TaskEventFor is a tasks event as person reads it (stream Hub.Render): the row as logged, with its personal fields (personalTaskKeys) read
// for person. The owner reads it as logged, which is as they read it; a person whose fields cannot be read gets none rather than the
// owner's. Any other event is nil, read as logged.
func (e *Env) TaskEventFor(person string, ev *stream.Event) *stream.Event {
	if ev.Topic != "tasks" || person == e.person() {
		return nil
	}
	task, ok := decoded(ev)
	if !ok {
		return nil
	}
	var theirs map[string]any
	if tid, ok := rpc.AsInt(task["id"]); ok {
		if rows, err := e.For(person).Tasks([]int64{tid}); err == nil {
			theirs = rows[tid]
		}
	}
	for _, k := range personalTaskKeys {
		task[k] = theirs[k]
	}
	return withData(ev, task)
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
