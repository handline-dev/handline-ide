package placement

import (
	"cmp"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/addr"
)

// taskAt is the open task an agent's next session is for: tasks.device is where it starts, kept once, "" until the task is placed.
type taskAt struct {
	id       int64
	device   string
	assigner string // the person who gave it, by key
}

// taskOf is the open task agent (its key) holds now, none (id 0) when it holds none.
func (p *Placer) taskOf(agent string) (taskAt, error) {
	t, err := team.TaskPlaceOf(p.DB, agent)
	if err != nil || t.Task == 0 {
		return taskAt{}, err
	}
	out := taskAt{id: t.Task, device: t.Device}
	if t.Device == "" {
		if out.assigner, err = addr.OwnerOf(p.DB, t.OpenedBy); err != nil {
			return taskAt{}, err
		}
	}
	return out, nil
}

// Where a task starts: a task names its machine (This device, or a pick kept earlier) or is placed on a shared machine its assigner may use.
// A task placed here is kept (keepDevice) when its session is first asked for, so every later start of it is on the same machine.
// A team with no shared machine other than the workspace's own keeps the workspace's machine, as before.

// pick is the machine a task of n's assigner starts on, "" when no machine is shared with them: of the machines shared (Share.Allows)
// with the assigner that can take a session now, one with an account of the agent logged in goes before one without (its task then
// waits there with the reason "no <vendor> login" until one is), then the least busy by CPU and sessions.
func (p *Placer) pick(n need) string {
	if p.Reg.ShareOf == nil || n.assigner == "" {
		return ""
	}
	type option struct {
		node     string
		loggedIn bool
		cpu      float64
		sessions int
	}
	var options []option
	machines := append([]string{p.Reg.Self}, p.Reg.Linked()...)
	slices.Sort(machines)
	for _, node := range slices.Compact(machines) {
		if !holdsCopy(n.home, node) {
			continue
		}
		share, err := p.Reg.ShareOf(node)
		if err != nil {
			p.log("placement: what %s shares could not be read, so it is left out: %v", node, err)
			continue
		}
		if share.Mode == config.ShareOff || !share.Allows(n.assigner) || !p.Reg.Takes(node).None() {
			continue
		}
		loggedIn := true
		if node != p.Reg.Self {
			b, _, heard := p.Reg.Heard(node)
			why := p.lacking(node, n, b, heard)
			if why.Kind != "" && why.Kind != nodes.WhyLogin && why.Kind != nodes.WhyAccount { // a version or a CLI it lacks: no session starts there
				continue
			}
			loggedIn = why.Kind == ""
		}
		p.mu.Lock()
		room, err := p.room(node)
		full := p.full(node) // a machine at its CPU limit is left to the others
		p.mu.Unlock()
		if full != "" {
			continue
		}
		if err != nil {
			p.log("placement: the load of %s could not be read, so it is left out: %v", node, err)
			continue
		}
		options = append(options, option{node, loggedIn, room.CPU, room.Sessions})
	}
	if len(options) == 0 {
		return ""
	}
	slices.SortFunc(options, func(a, b option) int {
		if a.loggedIn != b.loggedIn {
			if a.loggedIn {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.cpu, b.cpu), cmp.Compare(a.sessions, b.sessions), strings.Compare(a.node, b.node))
	})
	return options[0].node
}

// holdsCopy is whether node holds a checkout of the workspace whose checkout is on home: for now only home itself, the one place a
// desk is made (nodes.Registry.DiskOf), so a session never opens where its folder does not exist. A copy on each device widens this.
func holdsCopy(home, node string) bool { return node == home }

// keepDevice records the machine a task was placed on, once: a task that has one keeps it.
func (p *Placer) keepDevice(task int64, node string) {
	if err := db.SetTaskDevice(p.DB, task, node); err != nil {
		p.log("placement: the machine %s of its task was not kept: %v", node, err)
	}
}
