package watcher

import (
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/reads"
)

// Chat ends the command runs whose window is done with, and tells an agent's working state when it changes (chat.working). The first look
// tells nothing. ChatLines tells the rest of the chat topic.
type Chat struct {
	// Panes is what the terminal host says of the windows that run commands, and whether the machine a handle is on answered (nil:
	// every one did); nil, or nil from it, ends no run.
	Panes func() (map[string]term.PaneRun, func(handle string) bool)
	// Tail is the last rows of a run window, told to the run's agent when the run ends; nil tells no output.
	Tail func(handle string, rows int) []string
	// Log, when set, says why each run it ends as stopped was taken for gone: what the host listed of its window.
	Log func(format string, args ...any)
	// RunChanged, when set, is told the window of each run that started or ended since the last look (all of them at the first).
	RunChanged func(handle string)
	working    map[string]string
	running    bool              // a command run was still running at the last look
	runLooks   map[string]string // each run's start and state at the last look, by block
}

func (*Chat) Name() string { return "chat" }

func (*Chat) Tables() []string { return []string{"agent_view", "meta"} }

// Pending is whether a command run was still running at the last look, whose window ends without a write to a table.
func (c *Chat) Pending() bool { return c.running && c.Panes != nil }

func encoded(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func agentTarget(name string) map[string]any { return map[string]any{"screen": "agent", "id": name} }

func (c *Chat) Scan(q *sql.DB, emit Emit) error { return c.ScanMoved(q, emit, nil) }

func (c *Chat) ScanMoved(q *sql.DB, emit Emit, moved func(table string) bool) error {
	if moved == nil || moved("meta") || c.Pending() {
		if err := c.runs(q); err != nil {
			return err
		}
	}
	if moved == nil || moved("agent_view") {
		return c.workingStates(q, emit)
	}
	return nil
}

// runs ends the runs their windows are done with.
func (c *Chat) runs(q *sql.DB) error {
	if c.Panes != nil {
		var panes map[string]term.PaneRun
		host := func() (map[string]term.PaneRun, func(string) bool) {
			var answered func(string) bool
			panes, answered = c.Panes()
			return panes, answered
		}
		tell := cmdruns.Telling(c.Tail)
		ended := func(r *cmdruns.Run) func(db.Q) error {
			if r.State == "stopped" && c.Log != nil {
				listed := make([]string, 0, len(panes))
				for h, p := range panes {
					listed = append(listed, h+"="+p.Tag)
				}
				slices.Sort(listed)
				c.Log("  run %s stopped: window %s, run tag %q; the host listed %v", r.Block, r.Terminal, r.Tag(), listed)
			}
			return tell(r)
		}
		if err := cmdruns.Settle(q, host, cmdruns.Now(), ended); err != nil {
			return err
		}
	}
	all, err := cmdruns.All(q)
	if err != nil {
		return err
	}
	c.running = false
	seen := make(map[string]string, len(all))
	for _, r := range all {
		c.running = c.running || r.State == "running"
		seen[r.Block] = r.Tag() + " " + r.Terminal + " " + r.State
		if c.RunChanged != nil && c.runLooks[r.Block] != seen[r.Block] {
			c.RunChanged(r.Terminal)
		}
	}
	c.runLooks = seen
	return nil
}

func (c *Chat) workingStates(q *sql.DB, emit Emit) error {
	rows, err := q.Query("SELECT agent, view FROM agent_view ORDER BY agent")
	if err != nil {
		return err
	}
	defer rows.Close()
	var names []string
	now := map[string]map[string]any{}
	for rows.Next() {
		var name, view string
		if err := rows.Scan(&name, &view); err != nil {
			return err
		}
		names = append(names, name)
		now[name] = reads.WorkingOf(view)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	before := c.working
	c.working = map[string]string{}
	for _, name := range names {
		c.working[name] = encoded(now[name])
	}
	if before == nil {
		return nil
	}
	for _, name := range names {
		if before[name] != c.working[name] {
			if _, err := emit(stream.Entry{Topic: "chat", Type: "chat.working", Data: now[name], Agent: name, Target: agentTarget(name)}); err != nil {
				return err
			}
		}
	}
	return nil
}
