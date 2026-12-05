package reads

import (
	"context"
	"database/sql"
	"sort"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/settings"
)

// nodeStatus is node.status: every machine of this master, On or Off, its own first. This daemon is the master, so its own row is
// master, self and online; another is online while its heartbeat comes.
func (e *Env) nodeStatus(_ *rpc.Conn, _ map[string]any) (any, error) {
	self := joined.NodeIDOf(e.Home)
	clis := e.agentCLIs()
	rs, err := e.DB.QueryContext(context.Background(), `SELECT id, person, name, joined_at, last_seen, master_number, working, device, memory_max_gb, door,
		COALESCE(door_fp, '') FROM nodes ORDER BY id != ?, joined_at, id`, self)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	nodes := []any{}
	number := int64(1)
	for rs.Next() {
		var id, name string
		var on bool
		var person, seen, memMax sql.NullInt64
		var device, door sql.NullString
		var fp string
		var joined, master int64
		if err := rs.Scan(&id, &person, &name, &joined, &seen, &master, &on, &device, &memMax, &door, &fp); err != nil {
			return nil, err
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
		row := map[string]any{"id": id, "person": who, "name": name, "joined_at": ts(joined), "last_seen": last,
			"master_number": master, "master": id == self, "self": id == self, "online": id == self || e.NodeOnline != nil && e.NodeOnline(id),
			"on": on, "blockers": []any{}, "device": nil, "memory_max_gb": nil, "load": nil, "battery": nil, "version": nil, "door": nil,
			"set_aside": nil, "app": nil}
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
		if memMax.Valid {
			row["memory_max_gb"] = memMax.Int64
		}
		if id != self && e.NodeHeard != nil {
			if load, battery, v, ok := e.NodeHeard(id); ok {
				row["load"], row["battery"], row["version"] = load, battery, v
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
		var ps []any
		if id != self && e.NodeProjects != nil {
			if ps = e.NodeProjects(id); ps != nil {
				row["projects"] = ps
			}
		}
		if e.NodeBlockers != nil {
			row["blockers"] = e.NodeBlockers(id, clis, e.failedProjects(ps))
		}
		nodes = append(nodes, row)
	}
	newest := ""
	if e.NodeNewest != nil {
		newest = e.NodeNewest()
	}
	out := map[string]any{"master": map[string]any{"id": self, "number": number}, "nodes": nodes,
		"cluster": map[string]any{"name": ClusterName(e.DB), "machines": len(nodes)}, "newest": newest}
	if e.NodePlacement != nil && e.NodeManual != nil {
		agents := []any{}
		for _, a := range e.listAgents() {
			pl, err := e.NodePlacement(a)
			if err != nil { // one agent's row says it, and the others still show
				pl = map[string]any{"agent": a, "device": self, "why": "where it starts could not be read: " + err.Error(), "heavy": false, "heavy_s": 0, "memory_peak": 0}
			}
			agents = append(agents, pl)
		}
		mode := "auto"
		if e.NodeManual() {
			mode = "manual"
		}
		out["placement"] = map[string]any{"mode": mode, "agents": agents}
	}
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

// failedProjects is the names of the workspaces whose repo failed to clone, of a machine's projects (NodeProjects).
func (e *Env) failedProjects(ps []any) []string {
	var out []string
	for _, p := range ps {
		row, _ := p.(map[string]any)
		if row["state"] != "failed" {
			continue
		}
		key, _ := row["workspace"].(string)
		name := key
		if _, id, ok := actor.Parse(key); ok {
			_ = e.DB.QueryRowContext(context.Background(), "SELECT name FROM workspaces WHERE id = ?", id).Scan(&name)
		}
		out = append(out, name)
	}
	return out
}
