package reads

import (
	"fmt"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// historyKinds are the events a task's writes keep, in the same transaction as the change: they are the task's history.
var historyKinds = []sqltext.SQL{"task_new", "task_request", "task_begin", "edit_task", "block_task", "unblock_task", "queue_task", "draft_task", "task_start",
	"task_handoff", "task_report", "accept_task", "mark_task_done", "discard_task", "close_task", "reopen_task", "release_task", "merge_task",
	"comment_add", "comment_edit", "comment_delete"}

// editFields is how an edit_task event's keys read as fields, in the order a row lists them: the owner column is who works the task (its
// assignee), the reporter who answers for it (its owner).
var editFields = [][2]string{{"owner", "assignee"}, {"reporter", "owner"}, {"title", "title"}, {"body", "body"}, {"evidence", "evidence"}, {"priority", "priority"},
	{"estimate", "estimate"}, {"timeout", "timeout"}, {"pr", "pr"}, {"parent", "parent"}}

// historyState is the state an event leaves the task in: chat's stateAfter, and the three only the history shows.
func historyState(kind string, p map[string]any) (string, bool) {
	if s, ok := stateAfterEvent(kind, p); ok {
		return s, true
	}
	s, ok := map[string]string{"task_new": "opened", "task_request": "opened", "release_task": "released", "merge_task": "merged"}[kind]
	return s, ok
}

// taskHistory is task.history: every change to a task, one row per field changed (who, field, was, now, when), newest first. It is read
// from the events the task's writes keep, so there is one history: task.get's assignments read the same events. A state row's was is the
// state before it. Nothing here is ever rewritten or removed: a fix is a later row.
func (e *Env) taskHistory(c *rpc.Conn, params map[string]any) (any, error) {
	tid, err := optInt(params, "task")
	if err != nil || tid == nil {
		return nil, rpc.BadParam("task is a task number", "task")
	}
	t, err := queryOne(e.DB, "SELECT id, title FROM tasks WHERE id = ?", *tid)
	if err != nil {
		return nil, err
	}
	if t == nil {
		nf := rpc.NotFoundError(fmt.Sprintf("no task T%d", *tid))
		nf.Data = map[string]any{"what": "task", "id": *tid}
		return nil, nf
	}
	events, err := query(e.DB, "SELECT ts, agent, kind, payload FROM events WHERE kind IN ("+sqltext.Quoted(historyKinds)+") AND "+
		eventTask+" = ? ORDER BY id", *tid)
	if err != nil {
		return nil, err
	}
	title := t.str("title") // the title it was opened with: the first edit's old title, else the one it still has
	for _, ev := range events {
		if ev.str("kind") != "edit_task" {
			continue
		}
		if c, ok := decodeObject(ev.str("payload"))["title"].(map[string]any); ok {
			title = text(c["old"])
			break
		}
	}
	var rows []map[string]any
	state := ""
	for _, ev := range events {
		p, kind := decodeObject(ev.str("payload")), ev.str("kind")
		add := func(r map[string]any) map[string]any {
			r["at"], r["by"] = ts(ev["ts"]), ev.str("agent")
			rows = append(rows, r)
			return r
		}
		for _, r := range fieldRows(kind, ev.str("agent"), p, title) {
			add(r)
		}
		now, ok := historyState(kind, p)
		if ok {
			r := add(map[string]any{"field": "state", "was": state, "now": now})
			for _, key := range []string{"done", "report", "reason", "note"} {
				noteRow(r, p, key)
			}
			if w, ok := p["withdrew"].([]any); ok && len(w) > 0 { // the requests a lead's or the founder's discard closed with it
				r["withdrew"] = w
			}
			state = now
		}
	}
	out := make([]any, len(rows))
	for i, r := range rows {
		out[len(rows)-1-i] = r
	}
	return map[string]any{"task": *tid, "rows": out}, nil
}

// fieldRows are the rows of task.history one event by who makes, but for its time, its author and its state row: each field changed, what it
// was and what it is now. title is the title the task was opened with.
func fieldRows(kind, who string, p map[string]any, title string) []map[string]any {
	var rows []map[string]any
	add := func(field, was, now string) map[string]any {
		r := map[string]any{"field": field, "was": was, "now": now}
		rows = append(rows, r)
		return r
	}
	switch kind {
	case "task_new", "task_request":
		add("title", "", title)
		add("assignee", "", text(p["owner"]))
		tagRows(add, p["tags"], nil)
		if lines, ok := p["lines"].([]any); ok {
			for i, l := range lines {
				add("line", "", fmt.Sprintf("%d. %s", i+1, text(l)))
			}
		}
		if c := text(p["covers"]); c != "" {
			add("covers", "", c)
		}
	case "task_begin":
		add("title", "", title)
		add("assignee", "", who)
	case "edit_task":
		for _, f := range editFields {
			if c, ok := p[f[0]].(map[string]any); ok {
				add(f[1], text(c["old"]), text(c["new"]))
			}
		}
		if c, ok := p["request"].(map[string]any); ok {
			add("request", taskRef(c["old"]), taskRef(c["new"]))
		}
		if c, ok := p["tags"].(map[string]any); ok {
			tagRows(add, c["add"], c["remove"])
		}
		lineRows(add, p["lines"])
		if c, ok := p["covers"].(map[string]any); ok {
			add("covers", text(c["old"]), text(c["new"]))
		}
	case "task_handoff":
		noteRow(add("assignee", text(p["from"]), text(p["to"])), p, "note")
	case "block_task":
		add("blocked_by", "", fmt.Sprintf("T%d", int64(seconds(p["blocks_on"]))))
	case "unblock_task":
		add("blocked_by", fmt.Sprintf("T%d", int64(seconds(p["blocks_on"]))), "")
	case "merge_task":
		add("merged_into", "", fmt.Sprintf("T%d", int64(seconds(p["into"]))))
	case "comment_add", "comment_edit", "comment_delete":
		add("comment", text(p["was"]), text(p["now"]))["comment"] = int64(seconds(p["comment"]))
	}
	return rows
}

// noteRow gives a history row the text the event keeps under key, when it has one.
func noteRow(r, p map[string]any, key string) {
	if s := text(p[key]); s != "" {
		r["note"] = s
	}
}

// tagRows adds a tag row for each tag added (was empty) and each removed (now empty).
func tagRows(add func(field, was, now string) map[string]any, added, removed any) {
	for _, list := range []struct {
		tags any
		gone bool
	}{{removed, true}, {added, false}} {
		tags, _ := list.tags.([]any)
		for _, tag := range tags {
			if list.gone {
				add("tag", text(tag), "")
			} else {
				add("tag", "", text(tag))
			}
		}
	}
}

// taskRef is a payload's task number as T<n>: "" for none.
func taskRef(v any) string {
	if n := int64(seconds(v)); n > 0 {
		return fmt.Sprintf("T%d", n)
	}
	return ""
}

// text is a payload value as text: "" for none.
func text(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// lineRows adds a row for each done line an edit added (was empty), changed or dropped (now empty), as `n. text`.
func lineRows(add func(field, was, now string) map[string]any, lines any) {
	list, _ := lines.([]any)
	for _, l := range list {
		c, _ := l.(map[string]any)
		n, was, now := int64(seconds(c["n"])), text(c["old"]), text(c["new"])
		if was != "" {
			was = fmt.Sprintf("%d. %s", n, was)
		}
		if now != "" {
			now = fmt.Sprintf("%d. %s", n, now)
		}
		add("line", was, now)
	}
}
