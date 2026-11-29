package reads

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// unreadSQL counts, per task, the comments by others than the person (?2) above their marker (?3 is its prefix) or the floor (?1),
// whichever is higher.
const unreadSQL = "SELECT m.task_id AS task, COUNT(*) AS n, MIN(m.id) AS first, MAX(m.created_at) AS last FROM task_comments m " +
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

func (e *Env) unreadOf(tid int64) (unread, error) {
	r, err := queryOne(e.DB, unreadSQL+"AND m.task_id = ?4 GROUP BY m.task_id", e.seenFloor(), e.person(), db.SeenPrefixOf(e.person()), tid)
	if err != nil || r == nil {
		return unread{}, err
	}
	return unread{r.i("n"), r.i("first"), r.i("last")}, nil
}

func (e *Env) unreadAll() (map[int64]unread, error) {
	rows, err := query(e.DB, unreadSQL+"GROUP BY m.task_id", e.seenFloor(), e.person(), db.SeenPrefixOf(e.person()))
	if err != nil {
		return nil, err
	}
	out := map[int64]unread{}
	for _, r := range rows {
		out[r.i("task")] = unread{r.i("n"), r.i("first"), r.i("last")}
	}
	return out, nil
}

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

// askOfDraft is a run row's ask, the task's own words: the first line of its newest comment to the founder, else of its brief; nil
// when neither. A parent's comment is never one: the row opens on this task, which does not show it.
func (e *Env) askOfDraft(tid int64) (any, error) {
	comments, err := query(e.DB, "SELECT body FROM task_comments WHERE task_id = ? ORDER BY id DESC", tid)
	if err != nil {
		return nil, err
	}
	for _, m := range comments {
		if actor.IsPerson(addr.Lead(m.str("body"))) {
			return firstLine(withoutLead(m.str("body"))), nil
		}
	}
	brief, err := queryOne(e.DB, "SELECT r.body FROM task_requests l JOIN requests r ON r.id = l.request_id JOIN tasks t ON t.id = l.task_id "+
		"WHERE l.task_id = ? AND "+briefSQL, tid)
	if err != nil || brief == nil || strings.TrimSpace(brief.str("body")) == "" {
		return nil, err
	}
	return firstLine(brief.str("body")), nil
}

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
	for _, t := range open {
		switch st := b.state(t); st {
		case "draft":
			drafts++
		case "queued", "doing":
			if actingOf(t) == e.person() {
				needs++
				continue
			}
			if e.person() != actor.OwnerKey {
				continue
			}
			task, err := e.taskOf(t, st, b)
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
