package daemon

import (
	"slices"
	"strings"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/protocol/rpc"
)

// registerRunning serves running.list and running.stop: what agents started that still runs, on every machine, and a person's stop of
// it. A thing's id is its machine's node and its id there.
func (d *Daemon) registerRunning(s *rpc.Server) {
	s.Register("running.list", rpc.Method{Handler: d.runningList, Read: true})
	s.Register("running.stop", rpc.Method{Handler: d.runningStop})
}

// runningByNode is the rows of each machine.
func (d *Daemon) runningByNode() (map[string][]housekeeping.Row, error) {
	machines, err := d.nodes.Others()
	if err != nil {
		return nil, err
	}
	out := map[string][]housekeeping.Row{}
	if d.cleaner != nil {
		out[d.nodes.Self] = d.cleaner.Rows()
	}
	for _, node := range machines {
		out[node] = d.nodes.RunningOn(node)
	}
	return out, nil
}

func (d *Daemon) runningList(_ *rpc.Conn, _ map[string]any) (any, error) {
	byNode, err := d.runningByNode()
	if err != nil {
		return nil, err
	}
	things := []any{}
	for node, rows := range byNode {
		for _, r := range rows {
			task, err := dbpkg.TaskAt(d.db, r.Agent, r.Since)
			if err != nil {
				return nil, err
			}
			thing := map[string]any{"id": node + "/" + r.ID, "node": node, "agent": nil, "kind": r.Kind, "name": r.Name, "folder": nil,
				"ports": append([]int{}, r.Ports...), "since": time.Unix(r.Since, 0).UTC().Format(time.RFC3339), "memory_bytes": r.Memory,
				"state": r.State, "reason": nil, "stops_at": nil, "task": nil}
			if r.Listeners != nil {
				thing["listeners"] = *r.Listeners
			}
			if r.Agent != "" {
				thing["agent"] = r.Agent
			}
			if r.Folder != "" {
				thing["folder"] = r.Folder
			}
			if r.Reason != "" {
				thing["reason"] = r.Reason
			}
			if r.StopsAt != 0 {
				thing["stops_at"] = time.Unix(r.StopsAt, 0).UTC().Format(time.RFC3339)
			}
			if task != 0 {
				thing["task"] = task
			}
			things = append(things, thing)
		}
	}
	slices.SortFunc(things, func(a, b any) int {
		return strings.Compare(a.(map[string]any)["id"].(string), b.(map[string]any)["id"].(string))
	})
	return map[string]any{"things": things}, nil
}

func (d *Daemon) runningStop(_ *rpc.Conn, params map[string]any) (any, error) {
	list, ok := params["ids"].([]any)
	if !ok || len(list) == 0 {
		return nil, rpc.BadParam("ids is the ids of running.list to stop", "ids")
	}
	byNode := map[string][]string{}
	var results []any
	for _, value := range list {
		id, ok := value.(string)
		node, local, found := strings.Cut(id, "/")
		if !ok || !found {
			return nil, rpc.BadParam("ids is the ids of running.list to stop", "ids")
		}
		byNode[node] = append(byNode[node], local)
	}
	for node, ids := range byNode {
		var stopped []housekeeping.Stopped
		var err error
		switch {
		case node == d.nodes.Self && d.cleaner != nil:
			stopped, err = d.cleaner.Stop(ids, time.Now().Unix())
		default:
			stopped, err = d.nodes.StopRunning(node, ids)
		}
		if err != nil { // one machine that cannot be asked does not fail the others
			for _, id := range ids {
				stopped = append(stopped, housekeeping.Stopped{ID: id, Said: err.Error()})
			}
		}
		for _, s := range stopped {
			said := any(nil)
			if s.Said != "" {
				said = s.Said
			}
			results = append(results, map[string]any{"id": node + "/" + s.ID, "stopped": s.Stopped, "said": said})
		}
	}
	return map[string]any{"results": results}, nil
}
