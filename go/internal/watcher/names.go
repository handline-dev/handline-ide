package watcher

import (
	"database/sql"
	"errors"
	"sync/atomic"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/movestate"
)

// Names is a topic whose list a client reads again on any change (people.list, workspaces.list): a write to one of its tables is one
// event with no data. Its first look says nothing.
type Names struct {
	Topic  string
	tables []string
	// Extra is a count of what the tables do not hold (moves under way): one that moved is a change; nil is none.
	Extra func() int64
	seen  *int64
	extra atomic.Int64 // Extra as the last look read it
}

// The Names topics.
func People() *Names { return &Names{Topic: "people", tables: []string{"people"}} }
func Workspaces() *Names {
	return &Names{Topic: "workspaces", tables: []string{"workspaces", "agent_groups", "agent_group_changes", "workspace_carries", "actions"}, Extra: movestate.Default.Generation}
}

// Nodes is node.status's topic: its devices, and what keeps an agent off its workspace's machine (its vendor, the workspace's machine).
func Nodes() *Names { return &Names{Topic: "nodes", tables: []string{"nodes", "agents", "workspaces"}} }

// Pending is whether Extra has moved since the last look, which the database does not announce.
func (n *Names) Pending() bool { return n.Extra != nil && n.Extra() != n.extra.Load() }

func (n *Names) Name() string     { return n.Topic }
func (n *Names) Tables() []string { return n.tables }

func (n *Names) Scan(q *sql.DB, emit Emit) error {
	var c int64
	for _, t := range n.tables {
		var one int64
		if err := q.QueryRow("SELECT n FROM table_changes WHERE name = ?", t).Scan(&one); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		c += one
	}
	var extra int64
	if n.Extra != nil {
		extra = n.Extra()
	}
	moved := n.extra.Swap(extra) != extra
	before := n.seen
	n.seen = &c
	if before == nil || *before == c && !moved {
		return nil
	}
	_, err := emit(stream.Entry{Topic: n.Topic, Type: n.Topic + ".changed", Data: map[string]any{}})
	return err
}
