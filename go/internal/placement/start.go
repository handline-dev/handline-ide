package placement

import (
	"cmp"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
)

// Where an agent starts, the first that applies: the one its session runs on; the device its open task keeps; the one a person picked for
// it; with a task, the list of choose; with none, idleMachine.

// taskMachine is n with the machine its agent's next session starts on, in that order.
func (p *Placer) taskMachine(n need, fresh startKind) (need, error) {
	t, err := p.taskOf(n.agent)
	if err != nil {
		return n, err
	}
	n.task = t.id
	if fresh == withTerminal && team.HasTerminal(p.DB, n.agent) { // a session under way is where it runs, whatever device its task keeps
		at, err := team.SessionNodeOf(p.DB, n.agent)
		n.machine = cmp.Or(at, n.machine)
		return n, err
	}
	if t.device != "" {
		n.machine = t.device // a machine without a copy of the workspace holds it (lacks)
		return n, nil
	}
	pick, err := p.pickOf(n.agent, t.id)
	if err == nil && pick != "" && t.id != 0 {
		pick, err = p.ownPick(n.agent, t.assigner, pick)
	}
	if err != nil {
		return n, err
	}
	switch {
	case pick != "":
		n.machine, n.placed = pick, t.id != 0
	case t.id != 0:
		n.assigner = t.assigner
		n = p.choose(n)
	default:
		return p.idleMachine(n)
	}
	return n, nil
}

// pickOf is the device picked for agent as it counts for task (0 for none): a task a person set to Automatic goes by none.
func (p *Placer) pickOf(agent string, task int64) (string, error) {
	if task != 0 {
		auto, err := db.TaskDeviceAuto(p.DB, task)
		if err != nil || auto {
			return "", err
		}
	}
	return team.AgentDevicePick(p.DB, agent)
}

// ownPick is pick for work run for person: none when that is not agent's owner, whose devices the pick is among.
func (p *Placer) ownPick(agent, person, pick string) (string, error) {
	owner, err := addr.OwnerOf(p.DB, agent)
	if err != nil || person != owner {
		return "", err
	}
	return pick, nil
}

// idleMachine is n for an agent with no task and no pick: where its last conversation ran while that device can take it and is open to its
// person, else the first of the list that can take it now and holds its workspace, else the workspace's own machine when that is open to the
// person, busy or not. It never waits for a shared device to have room: a person who writes gets an answer.
func (p *Placer) idleMachine(n need) (need, error) {
	if p.Reg.ShareOf == nil || n.agent == "" {
		return n, nil
	}
	person, err := addr.OwnerOf(p.DB, n.agent)
	if err != nil || person == "" {
		return n, err
	}
	n.assigner = person
	last, err := team.SessionNodeOf(p.DB, n.agent)
	if err != nil {
		return n, err
	}
	p.mu.Lock()
	chosen := p.idle[n.agent]
	p.mu.Unlock()
	passes := p.passes(n.agent)
	list, _ := p.candidates(n)
	for _, node := range []string{last, chosen} {
		if node != "" && slices.ContainsFunc(list, func(c candidate) bool { return c.node == node && c.startable(passes) }) {
			n.machine = node
			return n, nil
		}
	}
	list = slices.DeleteFunc(list, func(c candidate) bool { return !c.holds || !c.startable(passes) })
	switch {
	case len(list) > 0:
		n.machine = slices.MinFunc(list, rank).node
		p.mu.Lock()
		if p.idle == nil {
			p.idle = map[string]string{}
		}
		p.idle[n.agent] = n.machine // the same answer until it starts: its desk is made before its terminal opens
		p.mu.Unlock()
	case !p.openTo(n.home, person):
		n.wait = hold.Reason{Kind: hold.DevicesClosed, Cause: "no device is open to you"}
	}
	return n, nil
}

// openTo is whether node is person's own or shares with them.
func (p *Placer) openTo(node, person string) bool {
	share, err := p.Reg.ShareOf(node)
	return err == nil && (share.Person == person || share.Allows(person))
}

// Automatic is the machine agent's next session would start on for person with no kept device and no pick, taskID its task (0 for none):
// "" when none can take it now.
func (p *Placer) Automatic(agent string, taskID int64, person string) (string, error) {
	n, err := p.needWith(agent, withoutTerminal)
	if err != nil || n.agent == "" {
		return "", err
	}
	n.task, n.machine, n.wait, n.moves, n.placed = taskID, n.home, hold.Reason{}, false, false
	if taskID != 0 {
		n.assigner = person
		n = p.choose(n)
	} else if n, err = p.idleMachine(n); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if why := p.lacks(n); !why.None() && !why.IsBusy() && why.Kind != hold.WorkspaceMoving {
		return "", nil
	}
	return n.machine, nil
}

// ConversationElsewhere is whether agent's next session opens on a machine other than the one its last conversation ran on: that machine
// has no copy of it, so a resume there finds nothing. An agent that never recorded a machine counts as on this one.
func (p *Placer) ConversationElsewhere(agent string) bool {
	key, err := paths.AgentKeyIn(p.DB, agent)
	if err != nil || key == "" {
		return false
	}
	last, err := team.SessionNodeOf(p.DB, key)
	if err != nil {
		return false
	}
	if last == p.Reg.Self {
		last = ""
	}
	return last != p.Next(agent)
}
