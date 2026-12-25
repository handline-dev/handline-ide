package watcher

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/sqltext"
)

// Agents is the agents topic over the rows agents.list sends (reads.AgentRows): a changed row is agent.changed with the whole row as
// data, and an agent no longer listed is agent.removed. A client puts
// the row in place of its listed one, so it carries every field the list does: a bare stored view would drop the queue count and the
// rest read beside it until the list is read again. A row carries the agent's name, workspace and owner, so a rename is agent.changed
// too. A row is read for the owner; the hub fills each other person's own fields as they read them (reads.EventFor), so a change in
// those alone (their seen mark, the agent's word to them) sends the row too. Its first look says nothing.
type Agents struct {
	Reads  *reads.Env
	seen   map[string]string
	others map[string]string // each agent's reads.OthersFields as last looked at
	query  sqltext.SQL       // tests: a read that fails part way
}

func (*Agents) Name() string { return "agents" }

// Spacing: each run recomputes the whole view (Spaced).
func (*Agents) Spacing() time.Duration { return HeavySpacing }

// Tables are those an agents.list row is read from that count their changes: the stored view, the roster, and the board its queue
// count, ready and founder fields come from (events: whether a task has begun; meta: a task's step count; prefs: a waited task put off), so a task that joins or leaves an agent's queue sends
// its row again. What no counted table holds shows at the next change of another: a role (the app reads the list
// again after it sets one), and the wall and fire, which follow usage and the clock.
func (*Agents) Tables() []string {
	return []string{"actions", "agent_state", "agent_view", "agents", "cursors", "events", "meta", "people", "prefs", "requests", "task_blocks",
		"task_requests", "task_turns", "tasks", "workspaces"}
}

func (a *Agents) Scan(q *sql.DB, emit Emit) error {
	rows, err := q.QueryContext(context.Background(), string(cmp.Or(a.query, "SELECT agent, view FROM agent_view")))
	if err != nil {
		return err
	}
	defer rows.Close()
	views := map[string]json.RawMessage{}
	for rows.Next() {
		var name, view string
		if err := rows.Scan(&name, &view); err != nil {
			return err
		}
		views[name] = json.RawMessage(view)
	}
	if err := rows.Err(); err != nil { // a read that stopped short is not a list with agents gone
		return err
	}
	listed, err := a.Reads.AgentRows(views)
	if err != nil {
		return err // as agents.list refuses it
	}
	now := make(map[string]string, len(listed))
	for name, row := range listed {
		b, err := json.Marshal(row)
		if err != nil {
			return fmt.Errorf("agent %s: %w", name, err)
		}
		now[name] = string(b)
	}
	others, err := a.Reads.OthersFields()
	if err != nil {
		return err
	}
	before, othersBefore := a.seen, a.others
	a.seen, a.others = now, others
	if before == nil {
		return nil
	}
	names := make([]string, 0, len(now))
	for name := range now {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		view := now[name]
		if before[name] == view && othersBefore[name] == others[name] {
			continue
		}
		target := map[string]any{"screen": "agent", "id": name}
		if _, err := emit(stream.Entry{Topic: "agents", Type: "agent.changed", Data: json.RawMessage(view), Agent: name, Target: target}); err != nil {
			return err
		}
	}
	gone := make([]string, 0)
	for name := range before {
		if _, here := now[name]; !here {
			gone = append(gone, name)
		}
	}
	slices.Sort(gone)
	for _, name := range gone {
		if _, err := emit(stream.Entry{Topic: "agents", Type: "agent.removed", Data: map[string]any{"key": name}, Agent: name}); err != nil {
			return err
		}
	}
	return nil
}
