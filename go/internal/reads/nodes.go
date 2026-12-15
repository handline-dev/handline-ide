package reads

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/settings"
	"github.com/handline/handline/go/scheduler/sysres"
)

// NodeFacts is what a machine's newest heartbeat and the hour before say of it; a nil field was not read.
type NodeFacts struct {
	Online  bool // heard from now; always, for the master's own
	Version string
	Battery *bool
	App     *NodeApp
	// CPU is its busy share now, CPUHour over the last hour, Mem its memory in use, each in percent of the whole machine.
	CPU, CPUHour, Mem *int
	Cores             int         // 0 when not read
	RAMTotal          int64       // its memory in bytes, 0 when not read
	Agents            *NodeAgents // the agents with a session there
	UpdateTo          string      // the version its Update installs, "" when it runs the newest it can take
	// MinutesOver is how many minutes of the last hour it was at or over pct busy; nil counts none.
	MinutesOver func(pct float64) int
	// OtherVersion is whether it takes no session for being on another Handline version than the master's.
	OtherVersion bool
	// Updating is whether a cluster update under way waits for it.
	Updating bool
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
	row["update_to"] = orNone(f.UpdateTo)
	row["version"], row["battery"], row["app"] = orNone(f.Version), orNull(f.Battery), orNull(f.App)
	row["cpu_hour_pct"], row["mem_pct"] = orNull(f.CPUHour), orNull(f.Mem)
	row["updating"] = f.Updating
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
	rs, err := e.DB.QueryContext(context.Background(), `SELECT n.id, n.person, d.name, n.joined_at, n.last_seen, n.master_number, n.working, n.device,
		n.cpu_limit_pct, n.door, COALESCE(n.door_fp, '') FROM nodes n LEFT JOIN devices d ON d.id = n.device ORDER BY n.id != ?, n.joined_at, n.id`, self)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	nodes := []any{}
	var offer []offerMachine
	number := int64(1)
	for rs.Next() {
		var id string
		var name sql.NullString
		var on bool
		var person, seen, cpuLimit sql.NullInt64
		var device, door sql.NullString
		var fp string
		var joined, master int64
		if err := rs.Scan(&id, &person, &name, &joined, &seen, &master, &on, &device, &cpuLimit, &door, &fp); err != nil {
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
			"device": nil, "cpu_limit_pct": nil, "door": nil}
		var f NodeFacts
		if e.Node != nil {
			f = e.Node(id)
			row["online"] = f.Online
		}
		f.on(row, owner || reader != "" && reader == who)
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
		m := offerMachine{id: id, takes: on && row["online"] == true && !f.OtherVersion}
		if cpuLimit.Valid && cpuLimit.Int64 > 0 && f.MinutesOver != nil {
			m.full = f.MinutesOver(float64(cpuLimit.Int64)) >= fullMinutes
		}
		offer = append(offer, m)
		nodes = append(nodes, row)
	}
	offered := map[string]bool{}
	if e.MoveOffer != nil && e.MoveOffer() {
		offered = moveOffers(offer)
	}
	for _, n := range nodes {
		row := n.(map[string]any)
		id := row["id"].(string)
		row["move_offer"] = offered[id]
	}
	newest := ""
	if e.NodeNewest != nil {
		newest = e.NodeNewest()
	}
	var update any
	if e.ClusterUpdate != nil {
		update = e.ClusterUpdate()
	}
	out := map[string]any{"master": map[string]any{"id": self, "number": number}, "nodes": nodes,
		"cluster": map[string]any{"name": ClusterName(e.DB), "machines": len(nodes)}, "newest": newest, "update": update}
	return out, rs.Err()
}

// ClusterName is the cluster's name (cluster_name, the board's); "" with no board or before the daemon's start gave it one.
func ClusterName(db *sql.DB) string {
	var name sql.NullString
	if db == nil {
		return ""
	}
	db.QueryRow("SELECT value FROM meta WHERE name = ?", settings.ClusterNameKey).Scan(&name)
	return name.String
}

// Machines is how many machines the cluster has, On or Off, as node.status lists them.
func Machines(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM nodes").Scan(&n)
	return n, err
}

// fullMinutes is how many minutes of the last hour a machine is at or over its CPU limit before its projects are offered a move.
const fullMinutes = 30

// offerMachine is a machine as the Move offer reads it: takes is whether a project may move to it (On, online and on the master's
// version), full is at or over its CPU limit for fullMinutes of the last hour.
type offerMachine struct {
	id          string
	takes, full bool
}

// moveOffers is the machines whose projects are offered a move (the move_offer setting): each one full while another that
// takes one is not. The offer only shows; nothing moves by itself.
func moveOffers(ms []offerMachine) map[string]bool {
	out := map[string]bool{}
	for _, m := range ms {
		if !m.full {
			continue
		}
		for _, o := range ms {
			if o.id != m.id && o.takes && !o.full {
				out[m.id] = true
				break
			}
		}
	}
	return out
}
