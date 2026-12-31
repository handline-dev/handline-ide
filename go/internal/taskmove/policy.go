package taskmove

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// Policy reads the caller, task and machines before a move action begins.
type Policy struct {
	DB          db.Q
	Self        string
	PickFor     func(agent, person string) (string, error)
	PickMove    func(agent, person string) (string, error)
	PickWaiting func(agent, person string) (string, error)
	Offline     func(agent string) (node string, offline bool)
	// Known is whether node is still a machine of the cluster.
	Known         func(node string) (bool, error)
	ShareOf       func(node string) (nodes.Share, error)
	Takes         func(node string) hold.Reason
	RunWhy        func(agent, person, node string) (string, error)
	WorkspaceWhy  func(agent, node string) (string, error)
	WaitingReason func(agent string) string
	LiveHold      func(agent string) hold.Reason
	// Asked is whether a question to person is open on the task, which then waits on them and on no other cause; nil is never.
	Asked func(task int64, person string) (bool, error)
	// Current is the device agent is on or would start on, Automatic the one it would start on with no choice kept.
	Current     func(agent string) string
	Automatic   func(agent string, task int64, person string) (string, error)
	DropSession func(tx *sql.Tx, agent, node string) error
}

// Prepare checks that the source is current, the person may move it and the target permits them.
func (p Policy) Prepare(in Request) (Plan, error) {
	plan, err := p.Source(in)
	if err != nil {
		return Plan{}, err
	}
	to := in.To
	switch to {
	case Automatic:
		return p.automatic(in, plan)
	case "this":
		to = in.CallerNode
	case "shared":
		picker := p.PickFor
		if !plan.Waiting && p.PickMove != nil {
			picker = p.PickMove
		}
		if plan.Waiting && p.PickWaiting != nil {
			picker = p.PickWaiting
		}
		to, err = picker(plan.Agent, in.Person)
		if err != nil {
			return Plan{}, err
		}
	}
	if to == "" {
		return Plan{}, rpc.Refused("No machine shared with you can take it now.", "device", "")
	}
	if to == in.From && (!plan.Waiting || plan.Move.WaitingCurrent) {
		return p.chooseCurrent(in, plan)
	}
	plan.Move.To = to
	if err := p.CheckTarget(plan); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

// Source checks whether this person may move the task, before choosing a target.
func (p Policy) Source(in Request) (Plan, error) {
	role, err := addr.PersonRole(p.DB, in.Person)
	if err != nil {
		return Plan{}, err
	}
	if !actor.IsPerson(in.Person) || role == "" {
		return Plan{}, rpc.Refused("Only a team member can move a task.", "role", "")
	}
	task, err := db.GetTask(p.DB, in.Task)
	if err != nil {
		return Plan{}, err
	}
	if task == nil {
		return Plan{}, rpc.NotFoundError("The task does not exist.")
	}
	if task.Ended() || actor.KindOf(task.Acting) != actor.Agent {
		return Plan{}, rpc.Refused("The task is not held by a working agent.", "state", "")
	}
	person := task.RunAs.String
	if person == "" {
		person, err = addr.OwnerOf(p.DB, task.Acting)
		if err != nil {
			return Plan{}, err
		}
	}
	current, held, err := db.CurrentTask(p.DB, task.Acting)
	if err != nil {
		return Plan{}, err
	}
	waiting := !held || current != in.Task
	if !waiting && person == in.Person {
		seat, err := paths.HiredFrom(p.DB, task.Acting)
		if err != nil {
			return Plan{}, err
		}
		if !team.HasTerminal(p.DB, task.Acting) && (seat != "" || in.From == "") {
			waiting, err = workrefs.Unstarted(p.DB, task.ID, task.Claim)
			if err != nil {
				return Plan{}, err
			}
		}
	}
	if waiting {
		if person != in.Person {
			return Plan{}, rpc.Refused("Only the person this agent works for can send a task that is still waiting.", "role", "")
		}
		if err := p.waitingTask(task); err != nil {
			return Plan{}, err
		}
	}
	device, err := db.EffectiveTaskDevice(p.DB, in.Task, p.Self)
	if err != nil {
		return Plan{}, err
	}
	if device != in.From || (!waiting && in.From == "") {
		return Plan{}, rpc.Refused("The task moved already.", "state", "")
	}
	known := true
	if in.From != "" {
		known, err = p.Known(in.From)
	}
	if err != nil {
		return Plan{}, err
	}
	offlineNode, offline := p.Offline(task.Acting)
	offline = in.From != "" && (!known || offline && offlineNode == in.From)
	if waiting && in.From != "" && p.Takes(in.From).Kind == hold.DeviceOffline {
		offline = true
	}
	if !offline && person != in.Person {
		return Plan{}, rpc.Refused("Change device can move another person's task only when its device is offline.", "state", "")
	}
	plan := Plan{Agent: task.Acting, SourceOffline: offline, Waiting: waiting, Move: taskwrites.DeviceMove{
		Task: in.Task, Claim: task.Claim, From: in.From, Person: in.Person, Holder: task.Acting, SourceOffline: offline, WaitingCurrent: waiting && held && current == in.Task, FromSession: !waiting && task.Device.String != in.From, Self: p.Self,
	}}
	return plan, nil
}

func (p Policy) waitingTask(task *db.Task) error {
	if !task.QueuedBy.Valid || task.QueuedBy.String == "" {
		return rpc.Refused("The task is a draft.", "state", "")
	}
	waits, err := db.TaskWaits(p.DB, task.ID)
	if err != nil {
		return err
	}
	if waits {
		return rpc.Refused("The task waits on another task.", "state", "")
	}
	_, person, err := paths.PersonSeat(p.DB, task.Acting)
	if err != nil {
		return err
	}
	if person != "" {
		return rpc.Refused(personSeatSerial, "state", "")
	}
	rules, _, err := team.AgentRules(p.DB, task.Acting)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if rule.Key == team.RuleLandBy {
			who, _ := rule.Value.(string)
			if team.Lands(who, task.Acting) {
				return rpc.Refused("Landing tasks run one at a time.", "state", "")
			}
		}
	}
	return nil
}

const personSeatSerial = "This agent does one task at a time for you, so the task starts when the current one ends."

// CheckTarget is repeated after draining; placement checks access again before a session opens.
func (p Policy) CheckTarget(plan Plan) error {
	share, err := p.ShareOf(plan.Move.To)
	if err != nil {
		return err
	}
	if !share.Allows(plan.Move.Person) {
		return rpc.Refused("That machine is not shared with you.", "device", "")
	}
	if why := p.Takes(plan.Move.To); !why.None() {
		refused := rpc.Refused(why.Clause(), "device", "")
		switch why.Version { // the reason itself may quote the device's build error
		case hold.VersionOlder:
			return failure(why.Name+" needs a Handline update", refused)
		case hold.VersionNewer:
			return failure("this main computer needs a Handline update", refused)
		}
		return refused
	}
	if p.WorkspaceWhy != nil {
		why, err := p.WorkspaceWhy(plan.Agent, plan.Move.To)
		if err != nil {
			return err
		}
		if why != "" {
			return rpc.Refused(why, "device", "")
		}
	}
	if plan.Waiting && p.RunWhy != nil {
		why, err := p.RunWhy(plan.Agent, plan.Move.Person, plan.Move.To)
		if err != nil {
			return err
		}
		if why != "" { // a menu's label, so a clause of a move's words starts it in lower case
			return failure(lowerFirst(why), rpc.Refused(why, "device", ""))
		}
	}
	return nil
}
