package reads

import (
	"context"
	"database/sql"
	"sort"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/settings"
	"github.com/handline/handline/go/scheduler/sysres"
)

// nodeStatus is node.status: every machine of this master, On or Off, its own first. This daemon is the master, so its own row is
// master, self and online; another is online while its heartbeat comes.
func (e *Env) nodeStatus(_ *rpc.Conn, _ map[string]any) (any, error) {
	self := joined.NodeIDOf(e.Home)
	clis := e.agentCLIs()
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
			"master_number": master, "master": id == self, "self": id == self, "online": id == self || e.NodeOnline != nil && e.NodeOnline(id),
			"on": on, "blockers": []any{}, "device": nil, "cpu_limit_pct": nil, "battery": nil, "version": nil, "door": nil,
			"set_aside": nil, "put_back": nil, "app": nil, "cpu_hour_pct": nil, "mem_pct": nil, "updating": e.NodeUpdating != nil && e.NodeUpdating(id), "update_pct": nil}
		e.setUpdatePct(row, id)
		if id == self {
			row["version"] = version.Sha
		}
		if door.String != "" {
			row["door"] = map[string]any{"addr": door.String, "fp": fp}
		}
		if id != self && e.NodeSetAside != nil {
			row["set_aside"] = e.NodeSetAside(id)
		}
		if id != self && e.NodeApp != nil {
			row["app"] = e.NodeApp(id)
		}
		if device.Valid && id != self { // the master's own device is its own, which no one paired
			row["device"] = device.String
		}
		if cpuLimit.Valid {
			row["cpu_limit_pct"] = cpuLimit.Int64
		}
		if e.NodeBusy != nil {
			if pct, ok := e.NodeBusy(id); ok {
				row["cpu_hour_pct"] = int(pct + 0.5)
			}
		}
		if e.NodeMem != nil {
			if pct := e.NodeMem(id); pct != nil {
				row["mem_pct"] = *pct
			}
		}
		if id != self && e.NodeHeard != nil {
			if battery, v, ok := e.NodeHeard(id); ok {
				row["battery"], row["version"] = battery, v
			}
		}
		if id != self && e.NodeCopy != nil {
			row["copy"] = e.NodeCopy(id)
		}
		if id != self && e.NodeLacks != nil {
			lacks := []any{}
			for _, a := range e.listAgents() {
				if why := e.NodeLacks(a, id); why != "" {
					lacks = append(lacks, map[string]any{"agent": a, "why": why})
				}
			}
			row["lacks"] = lacks
		}
		if e.NodeBlockers != nil {
			row["blockers"] = e.NodeBlockers(id, clis)
		}
		m := offerMachine{id: id, on: on, online: row["online"] == true}
		if cpuLimit.Valid && cpuLimit.Int64 > 0 && e.NodeFullMinutes != nil {
			m.full = e.NodeFullMinutes(id, float64(cpuLimit.Int64)) >= fullMinutes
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
		if id == self {
			continue
		}
		if row["put_back"], err = e.putBackOf(id); err != nil {
			return nil, err
		}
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

// agentCLIs is the agent CLIs the roster's agents run, each once and sorted: what a machine needs to take any of them.
func (e *Env) agentCLIs() []string {
	roster := team.NewRosterOn(e.DB, e.Home)
	in := map[string]bool{}
	for _, a := range e.listAgents() {
		if cfg, err := roster.Read(a); err == nil {
			v, _, _ := team.Parts(cfg)
			in[v] = true
		}
	}
	out := make([]string, 0, len(in))
	for v := range in {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// fullMinutes is how many minutes of the last hour a machine is at or over its CPU limit before its projects are offered a move.
const fullMinutes = 30

// offerMachine is a machine as the Move offer reads it: full is at or over its CPU limit for fullMinutes of the last hour.
type offerMachine struct {
	id               string
	on, online, full bool
}

// moveOffers is the machines whose projects are offered a move (the move_offer setting): each one full while another, On and online,
// is not. The offer only shows; nothing moves by itself.
func moveOffers(ms []offerMachine) map[string]bool {
	out := map[string]bool{}
	for _, m := range ms {
		if !m.full {
			continue
		}
		for _, o := range ms {
			if o.id != m.id && o.on && o.online && !o.full {
				out[m.id] = true
				break
			}
		}
	}
	return out
}

// putBackOf is node's row's put_back: what went back from its newest board put back (asideboard.RecordOf), nil when nothing did.
func (e *Env) putBackOf(node string) (any, error) {
	r, ok, err := asideboard.RecordOf(e.DB, node)
	if err != nil || !ok {
		return nil, err
	}
	ids := r.TaskIDs
	if ids == nil {
		ids = []int64{}
	}
	return map[string]any{"at": ts(r.At), "tasks": r.Tasks, "comments": r.Comments, "dones": r.Dones, "messages": r.Says, "task_ids": ids}, nil
}

// setUpdatePct gives a row its update download progress, only while a cluster update waits for that machine.
func (e *Env) setUpdatePct(row map[string]any, id string) {
	if row["updating"] != true || e.NodeUpdatePct == nil {
		return
	}
	if pct := e.NodeUpdatePct(id); pct != nil {
		row["update_pct"] = *pct
	}
}
