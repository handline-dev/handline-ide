package taskmove

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// Automatic is the destination that takes a person's choice away.
const Automatic = "automatic"

// agentAt is what an agent's device move starts from: its owner's person, the task it holds (nil for none), the device it is on and
// whether that one is offline or gone.
type agentAt struct {
	task    *db.Task
	current string
	offline bool
}

// Holding is the person agent works for now and the open task it holds, nil for none.
func (p Policy) Holding(agent string) (person string, task *db.Task, err error) {
	id, held, err := db.CurrentTask(p.DB, agent)
	if err != nil {
		return "", nil, err
	}
	if held {
		if task, err = db.GetTask(p.DB, id); err != nil {
			return "", nil, err
		}
		if task == nil || task.Ended() || task.Acting != agent {
			task = nil
		}
	}
	if task != nil && task.RunAs.String != "" {
		return task.RunAs.String, task, nil
	}
	person, err = addr.OwnerOf(p.DB, agent)
	return person, task, err
}

// Gone is whether node is no longer a machine of the cluster or is offline.
func (p Policy) Gone(node string) (bool, error) {
	if node == "" || p.Known == nil {
		return false, nil
	}
	known, err := p.Known(node)
	if err != nil || !known {
		return err == nil, err
	}
	return p.Takes(node).Kind == hold.DeviceOffline, nil
}

// PrepareAgent checks that the person may pick a device for the agent and plans what the pick does.
func (p Policy) PrepareAgent(in Request) (Plan, error) {
	person, task, err := p.Holding(in.Agent)
	if err != nil {
		return Plan{}, err
	}
	owner, err := addr.OwnerOf(p.DB, in.Agent)
	if err != nil {
		return Plan{}, err
	}
	// The pick stays with the agent, so only its owner makes one, and not while it runs a task for someone else.
	if !actor.IsPerson(in.Person) || owner != in.Person || person != in.Person {
		return Plan{}, rpc.Refused("Only the person this agent works for can pick its device.", "role", "")
	}
	at := agentAt{task: task, current: p.Current(in.Agent)}
	if !in.Again && in.From != at.current {
		return Plan{}, rpc.Refused("The agent moved already.", "state", "")
	}
	if at.offline, err = p.Gone(at.current); err != nil {
		return Plan{}, err
	}
	to := in.To
	if to == Automatic {
		if !at.offline {
			return p.settled(in, at, "")
		}
		work, err := p.workThere(in.Agent, task)
		if err != nil {
			return Plan{}, err
		}
		if !work {
			return p.letGo(in, at)
		}
		var id int64
		if task != nil {
			id = task.ID
		}
		if to, err = p.Automatic(in.Agent, id, in.Person); err != nil {
			return Plan{}, err
		}
		if to == "" {
			return Plan{}, rpc.Refused("No device can take it now.", "device", "")
		}
		return p.moveAgent(in, at, to, "")
	}
	if to == at.current {
		if err := p.checkPick(in.Agent, in.Person, to); err != nil {
			return Plan{}, err
		}
		return p.settled(in, at, to)
	}
	return p.moveAgent(in, at, to, to)
}

// settled records pick ("" for Automatic), and the same choice on the task in hand, moving nothing.
func (p Policy) settled(in Request, at agentAt, pick string) (Plan, error) {
	plan := Plan{Agent: in.Agent, Settled: true, Move: taskwrites.DeviceMove{Person: in.Person, From: at.current, To: at.current}}
	var unstarted bool
	if at.task != nil {
		plan.Move.Task, plan.Move.Claim = at.task.ID, at.task.Claim
		var err error
		if unstarted, err = p.unplaced(at.task); err != nil {
			return Plan{}, err
		}
	}
	task := at.task
	plan.Apply = func(tx *sql.Tx) error {
		if err := team.SetAgentDevicePick(tx, in.Agent, pick); err != nil || task == nil {
			return err
		}
		if pick != "" {
			return db.KeepTaskDeviceBy(tx, task.ID, pick, in.Person)
		}
		if unstarted {
			return db.ClearTaskDevice(tx, task.ID, task.Device.String)
		}
		return db.KeepTaskDeviceBy(tx, task.ID, task.Device.String, "")
	}
	return plan, nil
}

// workThere is whether a move would carry anything: a task that has begun, or with none, edits that may stay (agent.places).
func (p Policy) workThere(agent string, task *db.Task) (bool, error) {
	if task != nil {
		unstarted, err := workrefs.Unstarted(p.DB, task.ID, task.Claim)
		return !unstarted, err
	}
	if !team.HasTerminal(p.DB, agent) {
		return false, nil
	}
	return p.hasFolder(agent)
}

// letGo is Automatic off a lost device with no work there: beside the pick it takes away the device its unstarted task keeps and a
// session still recorded on a lost device, so the next start is placed by the start order. It moves nothing.
func (p Policy) letGo(in Request, at agentAt) (Plan, error) {
	plan, err := p.settled(in, at, "")
	if err != nil {
		return Plan{}, err
	}
	node, err := team.SessionNodeOf(p.DB, in.Agent)
	if err != nil {
		return Plan{}, err
	}
	lost, err := p.Gone(node)
	if err != nil {
		return Plan{}, err
	}
	task, settle := at.task, plan.Apply
	plan.Apply = func(tx *sql.Tx) error {
		if err := settle(tx); err != nil {
			return err
		}
		if task != nil && task.Device.String != "" { // settled keeps it while a session is open there
			if err := db.ClearTaskDevice(tx, task.ID, task.Device.String); err != nil {
				return err
			}
		}
		if lost && node != p.Self {
			return p.DropSession(tx, in.Agent, node)
		}
		return nil
	}
	return plan, nil
}

// unplaced is whether task has not started and no session of its is open, so its device can be let go.
func (p Policy) unplaced(task *db.Task) (bool, error) {
	current, held, err := db.CurrentTask(p.DB, task.Acting)
	if err != nil || held && current == task.ID && team.HasTerminal(p.DB, task.Acting) {
		return false, err
	}
	return workrefs.Unstarted(p.DB, task.ID, task.Claim)
}

// moveAgent plans the move to the device to, keeping pick: the task's move for an agent that holds one, else its conversation's.
func (p Policy) moveAgent(in Request, at agentAt, to, pick string) (Plan, error) {
	if at.task != nil {
		return p.moveHeld(in, at, to, pick)
	}
	if err := p.checkPick(in.Agent, in.Person, to); err != nil {
		return Plan{}, err
	}
	from, err := team.SessionNodeOf(p.DB, in.Agent)
	if err != nil {
		return Plan{}, err
	}
	if from == "" {
		from = p.Self
	}
	if from == to { // its conversation is there already: only the pick is recorded
		return p.settled(in, at, pick)
	}
	gone, err := p.Gone(from)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Agent: in.Agent, SourceOffline: gone, LongWait: true, Move: taskwrites.DeviceMove{Person: in.Person, From: from, To: to, SourceOffline: gone, Self: p.Self}}
	plan.Apply = func(tx *sql.Tx) error {
		if err := team.SetAgentDevicePick(tx, in.Agent, pick); err != nil {
			return err
		}
		if from == p.Self {
			return nil
		}
		return p.DropSession(tx, in.Agent, from)
	}
	return plan, nil
}

// moveHeld is moveAgent for an agent holding a task: that task's move, or for one placed nowhere yet only the choice.
func (p Policy) moveHeld(in Request, at agentAt, to, pick string) (Plan, error) {
	device, err := db.EffectiveTaskDevice(p.DB, at.task.ID, p.Self)
	if err != nil {
		return Plan{}, err
	}
	if device == "" {
		if err := p.checkPick(in.Agent, in.Person, to); err != nil {
			return Plan{}, err
		}
		plan := Plan{Agent: in.Agent, Settled: true, Move: taskwrites.DeviceMove{Task: at.task.ID, Claim: at.task.Claim, Person: in.Person, To: to}}
		plan.Apply = func(tx *sql.Tx) error {
			if err := team.SetAgentDevicePick(tx, in.Agent, pick); err != nil || pick == "" {
				return err
			}
			return db.KeepTaskDeviceBy(tx, at.task.ID, pick, in.Person)
		}
		return plan, nil
	}
	plan, err := p.Prepare(Request{Task: at.task.ID, Person: in.Person, From: device, To: to, RequestID: in.RequestID})
	if err != nil {
		return Plan{}, err
	}
	plan.LongWait = true
	task, kept := at.task.ID, plan.Apply
	plan.Apply = func(tx *sql.Tx) error {
		if kept != nil {
			if err := kept(tx); err != nil {
				return err
			}
		}
		if err := team.SetAgentDevicePick(tx, in.Agent, pick); err != nil {
			return err
		}
		if pick == "" {
			return db.ClearTaskChooser(tx, task)
		}
		return nil
	}
	return plan, nil
}

// checkPick is why the person cannot pick node for the agent: not shared with them, or no start is possible there.
func (p Policy) checkPick(agent, person, node string) error {
	return p.CheckTarget(Plan{Agent: agent, Waiting: true, Move: taskwrites.DeviceMove{Person: person, To: node}})
}

// automatic is task.move to automatic: it takes away the choice on the task, and moves it only off a device that is offline or gone.
func (p Policy) automatic(in Request, plan Plan) (Plan, error) {
	task, err := db.GetTask(p.DB, in.Task)
	if err != nil {
		return Plan{}, err
	}
	if !plan.SourceOffline {
		unplaced, err := p.unplaced(task)
		if err != nil {
			return Plan{}, err
		}
		plan.Settled, plan.Move.To = true, in.From
		plan.Apply = func(tx *sql.Tx) error {
			if unplaced && task.Device.String != "" {
				if err := db.ClearTaskDevice(tx, task.ID, task.Device.String); err != nil {
					return err
				}
			}
			return db.SetTaskDeviceAuto(tx, task.ID)
		}
		return plan, nil
	}
	to, err := p.Automatic(plan.Agent, task.ID, in.Person)
	if err != nil {
		return Plan{}, err
	}
	if to == "" || to == in.From {
		return Plan{}, rpc.Refused("No device can take it now.", "device", "")
	}
	plan.Move.To = to
	plan.Apply = func(tx *sql.Tx) error { return db.SetTaskDeviceAuto(tx, task.ID) }
	return plan, p.CheckTarget(plan)
}

// chooseCurrent is a press on the device the task is on: it keeps it there as the person's choice, moving nothing.
func (p Policy) chooseCurrent(in Request, plan Plan) (Plan, error) {
	task, err := db.GetTask(p.DB, in.Task)
	if err != nil {
		return Plan{}, err
	}
	if task.DeviceBy.String != "" {
		return Plan{}, rpc.Refused("The task is already on that machine.", "state", "")
	}
	person, err := addr.OwnerOf(p.DB, task.Acting)
	if err != nil {
		return Plan{}, err
	}
	if task.RunAs.String != "" {
		person = task.RunAs.String
	}
	if person != in.Person {
		return Plan{}, rpc.Refused("Only the person this agent works for can pick its device.", "role", "")
	}
	plan.Settled, plan.Move.To = true, in.From
	plan.Apply = func(tx *sql.Tx) error { return db.KeepTaskDeviceBy(tx, task.ID, in.From, in.Person) }
	return plan, p.checkPick(plan.Agent, in.Person, in.From)
}
