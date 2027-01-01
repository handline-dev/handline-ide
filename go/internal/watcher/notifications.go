package watcher

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// Notifications tells the person a task finished for (a for_you.notice), from the mark_task_done rows of the events table. The place
// reached is a cursor in the database, so a task done while the daemon was down is said when it is back, and one set before the stream
// existed starts at the newest row: history is not news.
type Notifications struct {
	Reads *reads.Env
}

func (*Notifications) Name() string { return "notifications" }

func (*Notifications) Tables() []string {
	// the rest: a done notice's workspace and the count it carries
	return []string{"agent_state", "agents", "cursors", "events", "github_connections", "macos_ask_items", "macos_asks", "meta", "people", "prefs", "prompt_blocks", "requests", "slow_spells", "task_blocks",
		"task_comments", "task_requests", "task_tags", "task_turns", "tasks", "workspaces"}
}

const eventsCursor = "stream:events"

// payloadOf is an event's payload when it is a JSON object, else nothing.
func payloadOf(s sql.NullString) map[string]any {
	if !s.Valid || len(s.String) == 0 || s.String[0] != '{' {
		return map[string]any{}
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(s.String)))
	dec.UseNumber()
	var out map[string]any
	if dec.Decode(&out) != nil {
		return map[string]any{}
	}
	return out
}

// truthy is whether a decoded JSON value is set: not null, false, 0, "" or an empty array or object.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, _ := x.Float64()
		return f != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

func (n *Notifications) Scan(q *sql.DB, emit Emit) error {
	last, err := Prime(q, eventsCursor, "SELECT COALESCE(MAX(id), 0) FROM events")
	if err != nil {
		return err
	}
	rows, err := q.QueryContext(context.Background(), "SELECT id, payload FROM events WHERE id > ? AND kind = 'mark_task_done' ORDER BY id", last)
	if err != nil {
		return err
	}
	type event struct {
		id   int64
		body sql.NullString
	}
	var events []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.id, &e.body); err != nil {
			rows.Close()
			return err
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, e := range events {
		payload := payloadOf(e.body)
		task, named := payload["task_id"]
		if done, has := payload["done"]; (!has || truthy(done)) && named && task != nil {
			if err := n.doneNotice(task, emit); err != nil {
				return err
			}
		}
		if err := db.SetCursor(q, eventsCursor, e.id); err != nil { // per row: an emit that fails does not repeat the ones before it
			return err
		}
	}
	return nil
}

// doneNotice tells the person a task finished for, silently (reads.Env.DoneFor says who, if anyone).
func (n *Notifications) doneNotice(task any, emit Emit) error {
	if n.Reads == nil {
		return nil
	}
	tid, err := strconv.ParseInt(fmt.Sprint(task), 10, 64)
	if err != nil {
		return nil
	}
	person, err := n.Reads.DoneFor(tid)
	if err != nil || person == "" {
		return err
	}
	r := n.Reads.For(person)
	notice, err := r.DoneNotice(tid)
	if err != nil || notice == nil {
		return err
	}
	_, count, err := r.ForYou()
	if err != nil {
		return err
	}
	_, err = emit(stream.Entry{Topic: "for_you", Type: "for_you.notice", Title: notice["body"].(string), Agent: person,
		Data: map[string]any{"notice": notice, "count": count}})
	return err
}
