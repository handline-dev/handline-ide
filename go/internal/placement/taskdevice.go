package placement

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
)

// taskAt is the open task an agent's next session is for: tasks.device is where it starts, kept once, "" until the task is placed.
type taskAt struct {
	id       int64
	device   string
	assigner string // the person it runs for, by key
}

// PickFor selects a shared machine for a person without changing the task or creating an agent seat.
func (p *Placer) PickFor(agent, person string) (string, error) {
	const ignoreLoad = false
	return p.pickFor(agent, person, nil, ignoreLoad)
}

// PickForWaiting lets a person's explicit send pass CPU load while checking each candidate.
func (p *Placer) PickForWaiting(agent, person string, accepts func(string) bool) (string, error) {
	const ignoreLoad = true
	return p.pickFor(agent, person, accepts, ignoreLoad)
}

// PickForMove lets an explicit running-task move pass the CPU limit.
func (p *Placer) PickForMove(agent, person string) (string, error) {
	const ignoreLoad = true
	return p.pickFor(agent, person, nil, ignoreLoad)
}

func (p *Placer) pickFor(agent, person string, accepts func(string) bool, ignoreLoad bool) (string, error) {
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
	n.helper = ignoreLoad
	return p.freeSharedFor(n, accepts, ignoreLoad), nil
}

// RoomForTask selects the machine a waiting task would use and checks its load.
func (p *Placer) RoomForTask(agent string, taskID int64) (string, string, hold.Reason, error) {
	task, err := db.GetTask(p.DB, taskID)
	if err != nil {
		return "", "", hold.Reason{}, err
	}
	if task == nil {
		return "", "", hold.Reason{}, fmt.Errorf("task no longer exists")
	}
	return p.roomForChoice(agent, task.RunAs.String, task.Device.String)
}

// RoomForNewTask asks the same question before a task has been written.
func (p *Placer) RoomForNewTask(agent, device string) (string, string, hold.Reason, error) {
	return p.roomForChoice(agent, "", device)
}

// CountsAsFull is whether busy, as RoomForTask answers it, is what a wait's words name: every device busy, or one at its CPU limit.
func CountsAsFull(busy hold.Reason) bool {
	return busy.Kind == hold.DevicesBusy || busy.Cause == atLimit
}

// roomForChoice is the machine picked, why no start fits it in words, "" when one does, and the busy condition behind that, if it is one.
func (p *Placer) roomForChoice(agent, person, device string) (string, string, hold.Reason, error) {
	n, err := p.needWith(agent, withoutTerminal)
	if err != nil {
		return "", "", hold.Reason{}, err
	}
	n.task, n.machine, n.wait = 0, n.home, hold.Reason{}
	n.moves, n.placed = false, false
	n.helper = true
	if n.machine == "" {
		n.machine = p.Reg.Self
	}
	if device == "" {
		if device, err = p.pickOf(n.agent, 0); err != nil {
			return "", "", hold.Reason{}, err
		}
	}
	if device != "" {
		n.machine = device
	} else if n, err = p.waitingTaskMachine(n, person); err != nil {
		return "", "", hold.Reason{}, err
	}
	if !n.wait.None() {
		busy := hold.Reason{}
		if n.wait.IsBusy() {
			busy = n.wait
		}
		return n.machine, n.wait.Text(), busy, nil
	}
	p.mu.Lock()
	why := p.full(n.machine)
	p.mu.Unlock()
	var busy hold.Reason
	if why == atLimit || why == underPressure {
		busy = p.on(hold.CPULimit, n.machine, why)
	}
	return n.machine, why, busy, nil
}

func (p *Placer) waitingTaskMachine(n need, person string) (need, error) {
	var err error
	if n.assigner, err = p.taskPerson(n.agent, person); err != nil {
		return n, err
	}
	return p.choose(n), nil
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
	person, err := p.taskPerson(n.agent, task.RunAs.String)
	if err != nil {
		return p.on(hold.DeviceUnfit, node, "its person could not be checked")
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
		out.assigner, err = p.taskPerson(agent, t.RunAs)
		if err != nil {
			return taskAt{}, err
		}
	}
	return out, nil
}

// taskPerson is the person whose accounts and devices the task's session uses.
func (p *Placer) taskPerson(agent, runAs string) (string, error) {
	if runAs != "" {
		return runAs, nil
	}
	return addr.OwnerOf(p.DB, agent)
}

// Relocates reports whether an open session must move before its next task. A task with recorded work returns to its kept device;
// one without a commit moves only for its initial placement, before it is in hand, to a shared device, a first-choice device, or the
// workspace's own device when it has room.
func (p *Placer) Relocates(agent string) bool {
	n, err := p.needWith(agent, withoutTerminal)
	if err != nil || n.task == 0 || !team.HasTerminal(p.DB, n.agent) {
		return false
	}
	at, err := team.SessionNodeOf(p.DB, n.agent)
	if err != nil {
		return false
	}
	if at == "" {
		at = p.Reg.Self
	}
	copy, err := workrefs.CurrentRow(p.DB, n.task)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false
	}
	if copy.SHA != "" || copy.ReportedSHA != "" {
		task, err := db.GetTask(p.DB, n.task)
		return err == nil && task != nil && task.Device.String != "" && task.Device.String != at
	}
	inHand, err := db.InHand(p.DB, n.agent, n.task)
	if err != nil || inHand {
		return false
	}
	if !n.moves {
		if n.assigner == "" {
			return false
		}
		list, _ := p.candidates(n)
		allowed := false
		for _, candidate := range list {
			if candidate.node == at {
				allowed = true
				break
			}
		}
		if allowed {
			return false
		}
		if !n.wait.None() {
			return true
		}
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

// WorkspaceMoveWhy refuses a move only when its workspace cannot reach the target.
func (p *Placer) WorkspaceMoveWhy(agent, node string) (string, error) {
	n, err := p.needOf(agent)
	if err != nil || n.wsID == 0 || p.hasCopy(n, node) {
		return "", err
	}
	if p.Copies == nil {
		return p.copyWait(n, node), nil
	}
	return p.Copies.Copyable(n.wsID), nil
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

// keepPlaced keeps the machine of n when it is a task placed on one. A task being moved keeps only what the move writes: a pick
// kept after the move closed the session would make the move refuse the task as moved already.
func (p *Placer) keepPlaced(n need, err error) {
	p.mu.Lock()
	_, moving := p.movingAgents[n.agent]
	p.mu.Unlock()
	if err == nil && n.placed && !moving {
		p.keepDevice(n.task, n.machine)
	}
}

// keepDevice records the machine a task was placed on, once: a task that has one keeps it.
func (p *Placer) keepDevice(task int64, node string) {
	if err := db.SetTaskDevice(p.DB, task, node); err != nil {
		p.log("placement: the machine %s of its task was not kept: %v", node, err)
	}
}
