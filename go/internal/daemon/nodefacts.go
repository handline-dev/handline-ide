package daemon

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/runner"
)

// nodeFacts is what node.status says of node from its newest heartbeat, the master's own as any other's, and the hour before.
func (d *Daemon) nodeFacts(node string) reads.NodeFacts {
	now := d.nodes.Now()
	f := reads.NodeFacts{Online: d.nodes.State(node).Up, Updating: d.nodeUpdating(node), UpdateTo: d.updateTo(node),
		MinutesOver: func(pct float64) int { return d.nodes.MinutesAtOrOver(node, now, pct) }}
	if pct, ok := d.nodes.BusyHour(node, now); ok {
		f.CPUHour = percent(pct, 100)
	}
	b, _, ok := d.nodes.Heard(node)
	if !ok {
		return f
	}
	f.Version, f.Battery = b.Version, &b.Battery
	if b.App != nil {
		f.App = &reads.NodeApp{Version: b.App.Version, Ready: b.App.Ready}
	}
	if f.Online {
		f.Mem, f.Cores, f.RAMTotal, f.Agents = memPct(b), b.Load.Cores, b.Load.RAMTotal, d.agentsOn(node)
		if b.Load.CPU != nil {
			f.CPU = percent(*b.Load.CPU, 100)
		}
	}
	if f.Updating {
		f.UpdatePct = downloaded(b)
	}
	return f
}

// agentsOn is the agents with a session on node, nil when they could not be read.
func (d *Daemon) agentsOn(node string) *reads.NodeAgents {
	open, err := db.OpenSessionsOn(d.db, node)
	if node == d.nodes.Self {
		open, err = db.OpenSessionsHere(d.db)
	}
	if err != nil {
		d.cfg.Log("node.status: the agents on %s were not counted: %v", node, err)
		return nil
	}
	out := &reads.NodeAgents{Total: len(open), Keys: []string{}}
	for _, s := range open {
		out.Keys = append(out.Keys, s.Agent)
		if s.Working {
			out.Working++
		}
	}
	return out
}

// percent is part of whole in whole percent, nil when whole is not known (0).
func percent(part, whole float64) *int {
	if whole <= 0 {
		return nil
	}
	p := int(part*100/whole + 0.5)
	return &p
}

// memPct is b's memory in use in percent, nil when it read none.
func memPct(b runner.Beat) *int {
	return percent(float64(b.Load.RAMTotal-b.Load.RAMFree), float64(b.Load.RAMTotal))
}

// downloaded is how much of its update download b's Mac app told is done, 0 to 100, nil when it told none.
func downloaded(b runner.Beat) *int {
	if b.App == nil || b.App.Progress == nil {
		return nil
	}
	return pctOf(float64(*b.App.Progress))
}

// updateTo is the version an Update of node installs, "" for none: the cluster's newest on the master, the master's own on another.
func (d *Daemon) updateTo(node string) string {
	b, _, ok := d.nodes.Heard(node)
	switch {
	case !ok:
		return ""
	case node == d.nodes.Self:
		return d.newestVersion()
	}
	return d.nodes.UpdateTo(b)
}
