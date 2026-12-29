package taskmove

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// Policy reads the caller, task and machines before a move action begins.
type Policy struct {
	DB      db.Q
	Self    string
	PickFor func(agent, person string) (string, error)
	Offline func(agent string) (node string, offline bool)
	IsOn    func(node string) (bool, error)
	ShareOf func(node string) (nodes.Share, error)
	Takes   func(node string) hold.Reason
}

// Prepare checks that the source is current, the person may move it and the target permits them.
func (p Policy) Prepare(in Request) (Plan, error) {
	plan, err := p.Source(in)
	if err != nil {
		return Plan{}, err
	}
	to := in.To
	switch to {
	case "this":
		to = in.CallerNode
	case "shared":
		to, err = p.PickFor(plan.Agent, in.Person)
		if err != nil {
			return Plan{}, err
		}
	}
	if to == "" {
		return Plan{}, rpc.Refused("No machine shared with you can take it now.", "device", "")
	}
	if to == in.From {
		return Plan{}, rpc.Refused("The task is already on that machine.", "state", "")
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
	current, held, err := db.CurrentTask(p.DB, task.Acting)
	if err != nil {
		return Plan{}, err
	}
	if !held || current != in.Task {
		return Plan{}, rpc.Refused("The task is not the agent's current task.", "state", "")
	}
	if task.Device.String == "" || task.Device.String != in.From {
		return Plan{}, rpc.Refused("The task moved already.", "state", "")
	}
	person := task.RunAs.String
	if person == "" {
		person, err = addr.OwnerOf(p.DB, task.Acting)
		if err != nil {
			return Plan{}, err
		}
	}
	_, stateErr := p.IsOn(in.From)
	if stateErr != nil && !errors.Is(stateErr, sql.ErrNoRows) {
		return Plan{}, stateErr
	}
	offlineNode, offline := p.Offline(task.Acting)
	offline = errors.Is(stateErr, sql.ErrNoRows) || offline && offlineNode == in.From
	if !offline && person != in.Person {
		return Plan{}, rpc.Refused("Take over is for a task whose device is offline.", "state", "")
	}
	plan := Plan{Agent: task.Acting, SourceOffline: offline, Move: taskwrites.DeviceMove{
		Task: in.Task, Claim: task.Claim, From: in.From, Person: in.Person, Holder: task.Acting, SourceOffline: offline,
	}}
	return plan, nil
}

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
		return rpc.Refused(why.Clause(), "device", "")
	}
	return nil
}
