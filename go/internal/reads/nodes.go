package reads

import (
	"context"
	"database/sql"
	"math"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// NodeFacts is what a machine's newest heartbeat and the hour before say of it; a nil field was not read.
type NodeFacts struct {
	Online  bool // heard from now; always, for the master's own
	Version string
	Battery *bool
	App     *NodeApp
	Relayed bool   // its link to the master is the relay
	Metered string // the mark on its network (runner.Beat.Mark), "" for none
	// CPU is its busy share now, CPUHour over the last hour, Mem its memory in use, each in percent of the whole machine.
	CPU, CPUHour, Mem *int
	Cores             int         // 0 when not read
	RAMTotal          int64       // its memory in bytes, 0 when not read
	Agents            *NodeAgents // the agents with a session there
	UpdateTo          string      // the version its Update installs, "" when it runs the newest it can take
	Updating          *NodeUpdating
}

// NodeUpdating is a machine's Mac app update in progress: its phase, and how far that phase is (0 to 1) when known.
type NodeUpdating struct {
	Phase    string   `json:"phase"`
	Fraction *float64 `json:"fraction,omitempty"`
}

// NodeApp is the Mac app around a machine's daemon: its version, and the newer one its channel has, "" for none.
type NodeApp struct {
	Version string `json:"version"`
	Ready   string `json:"ready"`
}

// NodeAgents is the agents with a session on a machine, in key order, and how many of them are mid-turn.
type NodeAgents struct {
	Working int      `json:"working"`
	Total   int      `json:"total"`
	Keys    []string `json:"keys"`
}

// on puts f on a node.status row. mine is whether the reader may see what runs there and how hard: the owner on every machine, a
// member on their own.
func (f NodeFacts) on(row map[string]any, mine bool) {
	if !mine {
		f.CPU, f.Cores, f.RAMTotal, f.Agents = nil, 0, 0, nil
	}
	row["cpu_pct"], row["cores"], row["ram_total"], row["agents"] = orNull(f.CPU), orNone(f.Cores), orNone(f.RAMTotal), orNull(f.Agents)
	row["update_to"], row["updating"] = orNone(f.UpdateTo), orNull(f.Updating)
	row["relayed"], row["metered"] = f.Relayed, orNone(f.Metered)
	row["version"], row["battery"], row["app"] = orNone(f.Version), orNull(f.Battery), orNull(f.App)
	row["cpu_hour_pct"], row["mem_pct"] = orNull(f.CPUHour), orNull(f.Mem)
}

// orNone is v, nil for its zero.
func orNone[T comparable](v T) any {
	var zero T
	if v == zero {
		return nil
	}
	return v
}

// orNull is *p, nil for none.
func orNull[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// nodeStatus is node.status: every machine of this master, On or Off, its own first. This daemon is the master, so its own row is
// master, self and online; another is online while its heartbeat comes.
func (e *Env) nodeStatus(c *rpc.Conn, _ map[string]any) (any, error) {
	self := joined.NodeIDOf(e.Home)
	team := e.listAgents()
	owner, reader := false, ""
	if c != nil {
		owner, reader = c.Caller.Role == "owner", devices.PersonOf(c)
	}
	held, err := workspacesByNode(e.DB)
	if err != nil {
		return nil, err
	}
	lent, err := lentWeek(e.DB, time.Now())
	if err != nil {
		return nil, err
	}
	rs, err := e.DB.QueryContext(context.Background(), `SELECT n.id, n.person, d.name, n.joined_at, n.last_seen, n.master_number, n.working, n.device,
		n.cpu_limit_pct, n.cellular_limit, n.door, COALESCE(n.door_fp, '') FROM nodes n LEFT JOIN devices d ON d.id = n.device ORDER BY n.id != ?, n.joined_at, n.id`, self)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	nodes := []any{}
	number := int64(1)
	for rs.Next() {
		var id string
		var name sql.NullString
		var on, cellular bool
		var person, seen, cpuLimit sql.NullInt64
		var device, door sql.NullString
		var fp string
		var joined, master int64
		if err := rs.Scan(&id, &person, &name, &joined, &seen, &master, &on, &device, &cpuLimit, &cellular, &door, &fp); err != nil {
			return nil, err
		}
		if !name.Valid { // the master's own row before it has a device, as db.NodeName names it
			name.String = sysres.MachineName()
		}
		var who, last any
		if person.Valid {
			who = actor.Key(actor.Person, person.Int64)
		}
		if seen.Valid {
			last = ts(seen.Int64)
		}
		if id == self {
			number = master
		}
		row := map[string]any{"id": id, "person": who, "name": name.String, "joined_at": ts(joined), "last_seen": last,
			"master_number": master, "master": id == self, "self": id == self, "online": id == self, "on": on, "blockers": []any{},
			"workspaces": held[id], "device": nil, "cpu_limit_pct": nil, "cellular_limit": cellular, "door": nil}
		var f NodeFacts
		if e.Node != nil {
			f = e.Node(id)
			row["online"] = f.Online
		}
		f.on(row, owner || reader != "" && reader == who)
		if err := e.withLastAction(row, id, actions.KindUpdate, actions.KindMakeMain); err != nil {
			return nil, err
		}
		if door.String != "" {
			row["door"] = map[string]any{"addr": door.String, "fp": fp}
		}
		if device.Valid {
			row["device"] = device.String
		}
		if cpuLimit.Valid {
			row["cpu_limit_pct"] = cpuLimit.Int64
		}
		if id != self && e.NodeCopy != nil {
			row["copy"] = e.NodeCopy(id)
		}
		if e.NodeBlockers != nil {
			row["blockers"] = e.NodeBlockers(id, team)
		}
		row["unshared_sessions"] = []any{}
		if e.NodeUnshared != nil {
			row["unshared_sessions"] = e.NodeUnshared(id)
		}
		share, err := settingsreg.ShareOf(e.Home, e.DB, id)
		if err != nil {
			return nil, err
		}
		row["shared"] = share.Mode != settingsreg.ShareOff
		row["lent_week"] = nil
		if w, ok := lent[id]; ok && id != self {
			row["lent_week"] = w
		}
		nodes = append(nodes, row)
	}
	newest := ""
	if e.NodeNewest != nil {
		newest = e.NodeNewest()
	}
	out := map[string]any{"master": map[string]any{"id": self, "number": number}, "nodes": nodes,
		"cluster": map[string]any{"name": settingsreg.ClusterName(e.DB), "machines": len(nodes)}, "newest": newest}
	return out, rs.Err()
}

// workspacesByNode is how many workspaces are on each machine, by node id.
func workspacesByNode(db *sql.DB) (map[string]int, error) {
	rs, err := db.QueryContext(context.Background(), "SELECT COALESCE(machine, ''), COUNT(*) FROM workspaces GROUP BY 1")
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[string]int{}
	for rs.Next() {
		var node string
		var n int
		if err := rs.Scan(&node, &n); err != nil {
			return nil, err
		}
		out[node] = n
	}
	return out, rs.Err()
}

// LentWeek is how many heavy runs of the main computer's a machine took over the last week, and their wall minutes.
type LentWeek struct {
	Runs    int     `json:"runs"`
	Minutes float64 `json:"minutes"`
}

// lentWeek is each machine's LentWeek at now, by node id, from the lent_run events of runs that ran there.
func lentWeek(db *sql.DB, now time.Time) (map[string]LentWeek, error) {
	rs, err := db.QueryContext(context.Background(), "SELECT json_extract(payload, '$.node'), COUNT(*), COALESCE(SUM(json_extract(payload, '$.minutes')), 0) "+
		"FROM events WHERE kind = 'lent_run' AND ts >= ? AND COALESCE(json_extract(payload, '$.home'), '') = '' GROUP BY 1",
		now.Add(-7*24*time.Hour).Unix())
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[string]LentWeek{}
	for rs.Next() {
		var node sql.NullString
		var w LentWeek
		if err := rs.Scan(&node, &w.Runs, &w.Minutes); err != nil {
			return nil, err
		}
		w.Minutes = math.Round(w.Minutes*10) / 10
		out[node.String] = w
	}
	return out, rs.Err()
}

// Machines is how many machines the cluster has, On or Off, as node.status lists them.
func Machines(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM nodes").Scan(&n)
	return n, err
}
