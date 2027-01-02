package placement

import (
	"cmp"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
)

// Where a task with no kept device starts: the person's solo device, or shared devices followed by their own together devices.
// Another person's unshared device and their own unshared standby devices are not on the list.

// The steps of the list, in order.
const (
	stepShared = iota + 1
	stepOwn
)

// candidate is a device on the list, with what stops it taking the task now: blocked for what a person fixes (it is offline, lacks the CLI
// or the copy), loggedOut for a login, full for being busy, which passes by itself.
type candidate struct {
	node                              string
	step, sessions                    int
	cpu                               float64
	holds, online                     bool
	blocked, loggedOut, full, ownHome bool
	solo                              bool
}

func (c candidate) startable(passes bool) bool {
	return !c.blocked && !c.loggedOut && (!c.full || passes)
}

// rank orders two devices: one with room, then the step, the copy of the workspace, the workspace's own machine among the person's own,
// one that is online, and the least busy.
func rank(a, b candidate) int {
	return cmp.Or(yesFirst(!a.full, !b.full), cmp.Compare(a.step, b.step), yesFirst(a.holds, b.holds), yesFirst(a.ownHome, b.ownHome),
		yesFirst(a.online, b.online), yesFirst(!a.loggedOut, !b.loggedOut), cmp.Compare(a.cpu, b.cpu), cmp.Compare(a.sessions, b.sessions),
		strings.Compare(a.node, b.node))
}

func yesFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// choose is n with the device picked for its task. When none can start it now, n waits and keeps none: for every device being busy, taken
// only when picked or closed to the person (need.wait), else for what stops the first on the list, which lacks then says of it.
func (p *Placer) choose(n need) need {
	if p.Reg.ShareOf == nil || n.assigner == "" {
		return n
	}
	list, standbyDevices := p.candidates(n)
	passes := p.passes(n.agent)
	best := func(of func(candidate) bool) (candidate, bool) {
		some := slices.DeleteFunc(slices.Clone(list), func(c candidate) bool { return !of(c) })
		if len(some) == 0 {
			return candidate{}, false
		}
		return slices.MinFunc(some, rank), true
	}
	if c, ok := best(func(c candidate) bool { return c.startable(passes) }); ok {
		n.machine, n.moves = c.node, c.step < stepOwn || c.ownHome && !c.full
		// The workspace's own machine, taken at the last step for want of any other, is not kept: the task goes where the workspace goes.
		n.placed = c.step < stepOwn || c.node != n.home || len(list) > 1
		return n
	}
	standby := standbyHold(list, standbyDevices, n.task)
	if c, ok := best(func(c candidate) bool { return !c.blocked && !c.loggedOut }); ok {
		if c.solo {
			n.machine = c.node
			return n
		}
		n.machine, n.wait = c.node, hold.Reason{Kind: hold.DevicesBusy, Cause: "every device is busy", Standby: standby}
		return n
	}
	if c, ok := best(func(candidate) bool { return true }); ok {
		n.machine = c.node
		if standby != nil && standby.Others == "offline" {
			n.wait = p.Reg.Takes(c.node)
			n.wait.Standby = standby
		}
		return n
	}
	if len(standbyDevices) != 0 {
		n.wait = hold.Reason{Kind: hold.DevicesStandby, Cause: "no other device to work", Standby: standby}
	} else {
		n.wait = hold.Reason{Kind: hold.DevicesClosed, Cause: "no device is open to you"}
	}
	return n
}

// freeShared is the device shared with n's person that a move to "shared" goes to, "" when none has room; one with their account logged in
// goes before one without.
func (p *Placer) freeShared(n need) string {
	const ignoreLoad = false
	return p.freeSharedFor(n, nil, ignoreLoad)
}

func (p *Placer) freeSharedFor(n need, accepts func(string) bool, ignoreLoad bool) string {
	if p.Reg.ShareOf == nil || n.assigner == "" {
		return ""
	}
	list, _ := p.candidates(n)
	list = slices.DeleteFunc(list, func(c candidate) bool {
		return c.step != stepShared || c.blocked || c.full && !ignoreLoad || accepts != nil && !accepts(c.node)
	})
	if len(list) == 0 {
		return ""
	}
	return slices.MinFunc(list, rank).node
}

// candidates is the devices on the list for n's person, and whether one of theirs is left off it for being taken only when picked.
func (p *Placer) candidates(n need) (list, standby []candidate) {
	machines, err := team.NodesByJoin(p.DB)
	if err != nil {
		p.log("placement: the devices could not be read: %v", err)
	}
	machines = append(machines, p.Reg.Self)
	slices.Sort(machines)
	for _, node := range slices.Compact(slices.Clone(machines)) {
		share, err := p.Reg.ShareOf(node)
		if err == nil && share.Person == n.assigner && p.ownTasksFor(n, node) == config.OwnTasksSolo {
			return []candidate{p.look(n, candidate{node: node, step: stepOwn, solo: true})}, nil
		}
	}
	for _, node := range slices.Compact(machines) {
		share, err := p.Reg.ShareOf(node)
		if err != nil {
			p.log("placement: what %s shares could not be read, so it is left out: %v", node, err)
			continue
		}
		c := candidate{node: node, step: stepShared}
		if share.Mode == config.ShareOff || !share.Allows(n.assigner) {
			if share.Person != n.assigner {
				continue
			}
			switch p.ownTasksFor(n, node) {
			case config.OwnTasksStandby:
				standby = append(standby, p.look(n, candidate{node: node, step: stepOwn}))
				continue
			default:
				c.step = stepOwn
			}
		}
		list = append(list, p.look(n, c))
	}
	return list, standby
}

func standbyHold(list, standby []candidate, task int64) *hold.Standby {
	standby = slices.DeleteFunc(slices.Clone(standby), func(c candidate) bool { return !c.startable(false) })
	if len(standby) == 0 {
		return nil
	}
	others := "none"
	for _, c := range list {
		if c.online && (c.blocked || c.loggedOut) {
			return nil
		}
		if c.online {
			others = "busy"
		} else if others == "none" {
			others = "offline"
		}
	}
	var other *string
	if len(list) == 1 {
		other = &list[0].node
	}
	return &hold.Standby{Device: slices.MinFunc(standby, rank).node, Others: others, Other: other, Task: task}
}

// look is c with what stops it taking n now, and its load.
func (p *Placer) look(n need, c candidate) candidate {
	c.holds = p.hasCopy(n, c.node)
	c.ownHome = c.step != stepShared && c.node == n.home
	c.online = p.Reg.Takes(c.node).None()
	c.blocked = !c.online || !c.holds && !p.copyable(n)
	if c.blocked {
		return c
	}
	if c.node == p.Reg.Self {
		c.loggedOut = p.ownModelWhy(n).Kind != ""
	} else {
		b, _, heard := p.Reg.Heard(c.node)
		switch why := p.lacking(c.node, n, b, heard); why.Kind {
		case "":
		case nodes.WhyLogin, nodes.WhyAccount:
			c.loggedOut = true
		default: // a version or a CLI it lacks: no session starts there
			c.blocked = true
			return c
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.updating[c.node+"\x00"+n.cli] != "" {
		c.blocked = true
		return c
	}
	if !n.helper && p.picked[n.agent] == c.node { // its own pick, whose terminal is not open yet, does not count against it
		p.reserved[c.node]--
		defer func() { p.reserved[c.node]++ }()
	}
	room, err := p.room(c.node)
	if err != nil {
		p.log("placement: the load of %s could not be read, so it takes nothing: %v", c.node, err)
		c.blocked = true
		return c
	}
	c.cpu, c.sessions, c.full = room.CPU, room.Sessions, p.full(c.node) != ""
	return c
}

// ownTasks is where node comes for its own person's tasks while it is not shared (the own_tasks setting), the default when none is set.
func (p *Placer) ownTasks(node string) string {
	choice, err := db.NodeOwnTasks(p.DB, node)
	if err != nil {
		p.log("placement: when %s takes its person's tasks could not be read: %v", node, err)
	}
	return cmp.Or(choice.String, config.OwnTasksTogether)
}

func (p *Placer) ownTasksFor(n need, node string) string {
	if n.policyNode == node {
		return n.policyValue
	}
	choice := p.ownTasks(node)
	if n.policyNode != "" && choice == config.OwnTasksSolo { // the pick would end the Solo on another device
		return config.OwnTasksTogether
	}
	return choice
}
