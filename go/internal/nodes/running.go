package nodes

import (
	"encoding/json"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/housekeeping"
)

func (r *Registry) logRunningCounts(node string, before, after []housekeeping.Row) {
	oldTotal, oldLeft := runningCounts(before)
	total, left := runningCounts(after)
	if oldTotal != total || oldLeft != left {
		r.log("nodes: %s running: %d total, %d left over", node, total, left)
	}
}

func runningCounts(rows []housekeeping.Row) (total, left int) {
	for _, row := range rows {
		if row.State == housekeeping.RunningLeft {
			left++
		}
	}
	return len(rows), left
}

func (r *Registry) putRunning(reply map[string]any, node string) error {
	r.putShownPorts(reply)
	starts, err := db.ConversationsBegan(r.DB, node, r.Self)
	if err != nil {
		return err
	}
	ages := map[string]any{}
	for agent, start := range starts {
		age := r.Now().Unix() - start.Began
		if age < 0 {
			continue
		}
		ages[agent] = map[string]any{"launch": start.Launch, "age_s": age}
	}
	reply["conversations"] = ages
	return r.sayData(reply, node)
}

func (r *Registry) putShownPorts(reply map[string]any) {
	if r.ShownPorts != nil {
		if ports, known := r.ShownPorts(); known {
			reply["shown_ports"] = append([]int{}, ports...)
		}
	}
}

// RunningOn is what the runner node's newest heartbeat says runs there; none while it is offline.
func (r *Registry) RunningOn(node string) []housekeeping.Row {
	if !r.State(node).Up {
		return nil
	}
	b, _, _ := r.Heard(node)
	return b.Running
}

// StopRunning has the runner node stop the things ids name.
func (r *Registry) StopRunning(node string, ids []string) ([]housekeeping.Stopped, error) {
	if !r.State(node).Up {
		return nil, ErrOffline
	}
	got, err := r.Call(node, "runner.running.stop", map[string]any{"ids": ids})
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(got["results"])
	if err != nil {
		return nil, err
	}
	var results []housekeeping.Stopped
	return results, json.Unmarshal(data, &results)
}

// Others is every machine but the main computer, in the order they joined.
func (r *Registry) Others() ([]string, error) { return r.others() }
