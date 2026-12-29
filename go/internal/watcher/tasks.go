package watcher

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/sqltext"
)

// recentS: a task that ended longer ago than this is no longer looked at for change, its comments apart.
const recentS = 86400

// taskLooked are the tasks looked at for change: open, or ended since ?.
const taskLooked = "((t.done_evidence IS NULL AND t.discarded_by IS NULL) OR COALESCE(t.done_at, t.discarded_at, 0) >= ?)"

const taskPrint = "SELECT t.id, t.title, t.owner, t.opened_by, t.priority, t.sent_at, t.queued_by, t.done_evidence, t.done_at, t.discarded_by, t.discarded_at, " +
	"t.timeout_s, t.parent_task, t.edited_at, t.delivered_at, t.device, t.run_as FROM tasks t WHERE " + taskLooked + " ORDER BY t.id"

// commentPrint is every task's comments: one on a task that ended long ago is a change too.
const commentPrint = "SELECT task_id, COUNT(*), MAX(id), MAX(edited_at) FROM task_comments GROUP BY task_id"

// What else makes a task change, each in one grouped read of its own table rather than a subquery per task. The linked requests are read
// for the looked-at tasks only: every task's, joined to requests each look, were most of an idle daemon's time.
var taskExtras = []struct {
	query sqltext.SQL
	since bool // takes the cutoff of taskLooked
}{
	{"WITH linked AS MATERIALIZED (SELECT l.task_id, r.state_at FROM tasks t JOIN task_requests l ON l.task_id = t.id JOIN requests r ON r.id = l.request_id " +
		"WHERE " + taskLooked + ") SELECT task_id, COUNT(*), MAX(state_at) FROM linked GROUP BY task_id", true},
	{"SELECT task_id, COUNT(*) FROM task_blocks GROUP BY task_id", false},
	{"SELECT task_id, COUNT(*), group_concat(agent), MAX(since) FROM task_turns GROUP BY task_id", false},
	{reads.TaskMoveActionsSQL, false},
	{db.ReviewEventsSQL, false}, // a story's sub-task Ready for the founder, or their OK or Redo
	// each person's read marker of a task (task_seen:<person>:<task>): reading its comments changes their unread count
	{"SELECT task, group_concat(mark) FROM (SELECT CAST(substr(name, instr(substr(name, 11), ':') + 11) AS INTEGER) AS task, " +
		"substr(name, 11) || '=' || row_id AS mark FROM cursors WHERE name LIKE 'task_seen:%' ORDER BY name) GROUP BY task", false},
}

// Tasks is the tasks topic: a task that appeared or changed (its fields, a comment, a request linked to it), as the spec's Task. Its
// first look says nothing.
type Tasks struct {
	Reads     *reads.Env
	Now       func() time.Time // nil is time.Now
	seen      map[int64]string
	commented map[int64]string // every task's comments as last seen
}

func (*Tasks) Name() string { return "tasks" }

// Tables are the tables its reads touch (tables_test.go holds a list to what they touch).
func (*Tasks) Tables() []string {
	return []string{"actions", "agent_state", "agents", "cursors", "events", "meta", "people", "prefs", "requests", "task_blocks", "task_comments", "task_requests", "task_tags",
		"task_turns", "tasks"} // prefs: a Later puts a task off
}

// rowsPrint reads every row of query as text, keyed by its first column, so two reads are equal exactly when the rows are.
func rowsPrint(q *sql.DB, query sqltext.SQL, args ...any) (map[int64]string, error) {
	rows, err := q.QueryContext(context.Background(), string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		var b strings.Builder
		for _, v := range vals {
			fmt.Fprintf(&b, "%T:%v|", v, v)
		}
		id, _ := vals[0].(int64)
		out[id] = b.String()
	}
	return out, rows.Err()
}

func (t *Tasks) Scan(q *sql.DB, emit Emit) error {
	now := time.Now
	if t.Now != nil {
		now = t.Now
	}
	since := now().Unix() - recentS
	print, err := rowsPrint(q, taskPrint, since)
	if err != nil {
		return err
	}
	for _, x := range taskExtras {
		var args []any
		if x.since {
			args = append(args, since)
		}
		extra, err := rowsPrint(q, x.query, args...)
		if err != nil {
			return err
		}
		for id := range print {
			print[id] += "#" + extra[id]
		}
	}
	comments, err := rowsPrint(q, commentPrint)
	if err != nil {
		return err
	}
	before, commented := t.seen, t.commented
	t.seen, t.commented = print, comments
	if before == nil {
		return nil
	}
	var changed []int64
	for id := range print {
		if before[id] != print[id] || commented[id] != comments[id] {
			changed = append(changed, id)
		}
	}
	for id := range comments {
		if _, looked := print[id]; !looked && commented[id] != comments[id] {
			changed = append(changed, id)
		}
	}
	for id := range commented { // its last comment deleted
		if _, looked := print[id]; !looked && comments[id] == "" {
			changed = append(changed, id)
		}
	}
	slices.Sort(changed)
	tasks, err := t.Reads.Tasks(changed)
	if err != nil {
		return err
	}
	for _, id := range changed {
		task, ok := tasks[id]
		if !ok {
			continue
		}
		owner, _ := task["to"].(string)
		title, _ := task["title"].(string)
		if _, err := emit(stream.Entry{Topic: "tasks", Type: "task.changed", Data: task, Agent: owner, Title: title,
			Target: map[string]any{"screen": "tasks", "id": fmt.Sprint(id)}}); err != nil {
			return err
		}
	}
	return nil
}
