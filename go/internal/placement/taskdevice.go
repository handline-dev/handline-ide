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
	"github.com/handline/handline/go/kit/hold"
)

// taskAt is the open task an agent's next session is for: tasks.device is where it starts, kept once, "" until the task is placed.
type taskAt struct {
	id       int64
	device   string
	assigner string // the person who gave it, by key
}

// PickFor selects a shared machine for a person without changing the task or creating an agent seat.
func (p *Placer) PickFor(agent, person string) (string, error) {
	_, seat, err := team.FindSeat(p.DB, agent, person)
	if err != nil {
		return "", err
	}
	if seat != "" {
		agent = seat
	}
	n, err := p.needWith(agent, withoutTerminal)
	if err != nil {
		return "", err
	}
	n.assigner = person
	return p.pick(n), nil
}

// taskShare holds an assigned task when its person's access to the machine was removed.
func (p *Placer) taskShare(n need, node string) hold.Reason {
	if n.task == 0 {
		return hold.Reason{}
	}
	if p.Reg.ShareOf == nil {
		return p.on(hold.DeviceUnfit, node, "its sharing could not be checked")
	}
	share, err := p.Reg.ShareOf(node)
	if err != nil {
		return p.on(hold.DeviceUnfit, node, "its sharing could not be checked")
	}
	task, err := db.GetTask(p.DB, n.task)
	if err != nil || task == nil {
		return p.on(hold.DeviceUnfit, node, "the task could not be checked")
	}
	person := task.RunAs.String
	if person == "" {
		person, err = addr.OwnerOf(p.DB, n.agent)
		if err != nil {
			return p.on(hold.DeviceUnfit, node, "its person could not be checked")
		}
	}
	if !share.Allows(person) {
		return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: p.Reg.NodeName(node) + " is not shared with " + p.personName(person)}
	}
	return hold.Reason{}
}

// taskOf is the open task agent (its key) holds now, none (id 0) when it holds none.
func (p *Placer) taskOf(agent string) (taskAt, error) {
	t, err := team.TaskPlaceOf(p.DB, agent)
	if err != nil || t.Task == 0 {
		return taskAt{}, err
	}
	out := taskAt{id: t.Task, device: t.Device}
	if t.Device == "" {
		if out.assigner = t.RunAs; out.assigner == "" { // whoever took it over is the person it is placed for
			if out.assigner, err = addr.OwnerOf(p.DB, t.OpenedBy); err != nil {
				return taskAt{}, err
			}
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
		holds    bool
		loggedIn bool
		cpu      float64
		sessions int
	}
	var options []option
	machines := append([]string{p.Reg.Self}, p.Reg.Linked()...)
	slices.Sort(machines)
	for _, node := range slices.Compact(machines) {
		holds := p.hasCopy(n, node)
		if !holds && !p.copyable(n) {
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
		options = append(options, option{node, holds, loggedIn, room.CPU, room.Sessions})
	}
	if len(options) == 0 {
		return ""
	}
	slices.SortFunc(options, func(a, b option) int {
		if a.holds != b.holds {
			if a.holds {
				return -1
			}
			return 1
		}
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

// Relocates is whether agent's open session, running here or on another machine, is where its task may not start: the task has no
// machine kept yet and is placed (pick) on one other than the machine its session runs on. A task that names its machine (This device) or
// has one kept never moves its session, and no machine shared with its assigner leaves it where it runs.
func (p *Placer) Relocates(agent string) bool {
	n, err := p.needWith(agent, withoutTerminal)
	if err != nil || n.task == 0 || !n.placed || !team.HasTerminal(p.DB, n.agent) {
		return false
	}
	at, err := team.SessionNodeOf(p.DB, n.agent)
	if err != nil {
		return false
	}
	if at == "" {
		at = p.Reg.Self
	}
	return n.machine != at
}

// Copies is what placement asks of the workspace copies (wscopy.Copier).
type Copies interface {
	// Holds is whether node holds workspace ws: its own machine, or one with a copy.
	Holds(ws int64, node string) bool
	// Copyable is why ws cannot be copied to another machine, "" when it can.
	Copyable(ws int64) string
	// Wait is why node holds no copy of ws yet, in words that name both.
	Wait(ws int64, node string) string
}

// hasCopy is whether node holds the workspace n's task is of: its own machine, or one with a copy of it.
func (p *Placer) hasCopy(n need, node string) bool {
	if p.Copies != nil && n.wsID != 0 {
		return p.Copies.Holds(n.wsID, node)
	}
	return node == n.home || n.home == "" && node == p.Reg.Self // a workspace that names no machine is on the main computer's
}

// copyWait is why node does not hold the workspace yet, said of both by name.
func (p *Placer) copyWait(n need, node string) string {
	if p.Copies != nil && n.wsID != 0 {
		if why := p.Copies.Wait(n.wsID, node); why != "" {
			return why
		}
	}
	return n.wsName + " is not on " + p.name(node)
}

// copyable is whether a machine that holds no copy of the workspace yet may still be picked: one is made there.
func (p *Placer) copyable(n need) bool {
	return p.Copies != nil && n.wsID != 0 && p.Copies.Copyable(n.wsID) == ""
}

// keepPlaced keeps the machine of n when it is a task placed on one.
func (p *Placer) keepPlaced(n need, err error) {
	if err == nil && n.placed {
		p.keepDevice(n.task, n.machine)
	}
}

// keepDevice records the machine a task was placed on, once: a task that has one keeps it.
func (p *Placer) keepDevice(task int64, node string) {
	if err := db.SetTaskDevice(p.DB, task, node); err != nil {
		p.log("placement: the machine %s of its task was not kept: %v", node, err)
	}
}
