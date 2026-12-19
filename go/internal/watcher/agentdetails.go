package watcher

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// AgentDetails is agent.detail on the agents topic: what agent.get adds to an agent's row (reads.Env.AgentDetailExtra), sent whole when
// it changes, so a client keeps an open agent.get current without reading it again; agent.changed brings the row. A look works the
// detail out again only for the agents whose rows moved in the tables keyed by agent, and for every agent when another table it reads
// moved or an open prompt or input hold ran out its time (reads.Env.DetailDue). What is read outside the named tables shows with the
// agent's next change of its rows: the branch and project rules (disk), the cluster's sandbox default and input hold limit (files),
// whether its session has had a prompt (events of kinds that are not counted), and its account's label (accounts keeps no changes). Its first look says nothing.
type AgentDetails struct {
	Reads   *reads.Env
	seen    map[string]string // by agent: the detail last sent
	rows    map[string]string // by agent: its rows in the keyed tables
	due     int64
	origins map[string]string // by recorded worktree: its GitHub repo, which does not change under a worktree
}

func (*AgentDetails) Name() string { return "agent_details" }

// Tables are the keyed tables and the rest of what the detail reads, the workspaces (an agent's mode and session mode fall back on its
// workspace's).
func (*AgentDetails) Tables() []string {
	return []string{"agent_state", "agent_view", "agents", "input_holders", "macos_ask_items", "macos_asks", "prompt_blocks", "workspaces"}
}

// Pending is whether an open prompt or input hold has run out its time since the last look.
func (w *AgentDetails) Pending() bool { return w.due != 0 && time.Now().Unix() >= w.due }

func (w *AgentDetails) Scan(q *sql.DB, emit Emit) error {
	return w.look(q, emit, func(string) bool { return true })
}

func (w *AgentDetails) ScanMoved(q *sql.DB, emit Emit, moved func(table string) bool) error {
	return w.look(q, emit, moved)
}

func (w *AgentDetails) look(_ *sql.DB, emit Emit, moved func(table string) bool) error {
	rows, err := w.Reads.AgentDetailRows()
	if err != nil {
		return err
	}
	due, err := w.Reads.DetailDue() // before the details: a time that runs out while they are read is due at the next look
	if err != nil {
		return err
	}
	all := w.seen == nil || w.Pending()
	for _, t := range w.Tables() {
		if moved(t) && !slices.Contains(reads.AgentDetailKeyed, t) {
			all = true
		}
	}
	if w.origins == nil {
		w.origins = map[string]string{}
	}
	now := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		if !strings.HasPrefix(rows[name], "agents\x00") { // not on the roster: no agent.get answers for it
			continue
		}
		if !all && rows[name] == w.rows[name] {
			if d, ok := w.seen[name]; ok {
				now[name] = d
				continue
			}
		}
		extra, err := w.Reads.AgentDetailExtra(name, w.origin)
		if err != nil {
			return fmt.Errorf("agent %s: %w", name, err)
		}
		b, err := json.Marshal(extra)
		if err != nil {
			return fmt.Errorf("agent %s: %w", name, err)
		}
		now[name] = string(b)
	}
	first := w.seen == nil
	if first {
		w.seen = map[string]string{}
	}
	for _, name := range slices.Sorted(maps.Keys(now)) {
		if first || w.seen[name] == now[name] {
			continue
		}
		data := map[string]any{}
		if err := json.Unmarshal([]byte(now[name]), &data); err != nil {
			return err
		}
		data["key"] = name
		target := map[string]any{"screen": "agent", "id": name}
		if _, err := emit(stream.Entry{Topic: "agents", Type: "agent.detail", Data: data, Agent: name, Target: target}); err != nil {
			w.rows = nil // every agent is worked out again at the next look, and only what differs from what was sent is told
			return err
		}
		w.seen[name] = now[name]
	}
	w.seen, w.rows, w.due = now, rows, due
	return nil
}

// origin is reads.OriginRepo, asked again for a worktree until it names one.
func (w *AgentDetails) origin(recorded string) string {
	r, ok := w.origins[recorded]
	if !ok {
		if r = reads.OriginRepo(recorded); r != "" {
			w.origins[recorded] = r
		}
	}
	return r
}
