package taskmove

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
)

// Place is a machine that can be shown in a task's Run on menu.
type Place struct {
	Node              string  `json:"node"`
	Shared            bool    `json:"shared"`
	LoggedIn          bool    `json:"logged_in"`
	UnavailableReason *string `json:"unavailable_reason"`
}

// Places is the task's move eligibility and the machines available to its reader.
type Places struct {
	CanMove    bool        `json:"can_move"`
	WaitReason *string     `json:"wait_reason"`
	WaitCause  *hold.Cause `json:"wait_cause,omitempty"`
	Shared     *string     `json:"shared"`
	Places     []Place     `json:"places"`
	choice
}

// ListPlaces uses the move policy for the source and each possible target.
func (p Policy) ListPlaces(taskID int64, person string, loggedIn func(agent, person, node string) (bool, error)) (Places, error) {
	out := Places{Places: []Place{}}
	task, err := db.GetTask(p.DB, taskID)
	if err != nil {
		return out, err
	}
	if task == nil {
		return out, rpc.NotFoundError("The task does not exist.")
	}
	if out.WaitCause, err = p.waitCause(task, person); err != nil {
		return out, err
	}
	device, err := db.EffectiveTaskDevice(p.DB, taskID, p.Self)
	if err != nil {
		return out, err
	}
	plan, err := p.Source(Request{Task: taskID, Person: person, From: device})
	if err != nil {
		var refusal *rpc.Error
		if !errors.As(err, &refusal) {
			return out, err
		}
		if refusal.Message == personSeatSerial {
			why := personSeatSerial
			out.WaitReason = &why
		}
	} else {
		if plan.Waiting {
			raw, _, err := db.Meta(p.DB, fmt.Sprintf("taskhold:%d", taskID))
			if err != nil {
				return out, err
			}
			var rec struct {
				Why string `json:"why"`
			}
			if plan.Move.WaitingCurrent && device == "" && p.WaitingReason != nil {
				rec.Why = p.WaitingReason(plan.Agent)
			} else {
				_ = json.Unmarshal([]byte(raw), &rec)
			}
			if rec.Why != "" {
				out.WaitReason = &rec.Why
			} else {
				why := "Waiting for its agent or a helper"
				out.WaitReason = &why
			}
		}
		_, running, err := actions.RunningOf(p.DB, actions.KindTaskMove, "t"+strconv.FormatInt(taskID, 10))
		if err != nil {
			return out, err
		}
		out.CanMove = !running
	}
	if actor.KindOf(task.Acting) == actor.Agent {
		picker := p.PickFor
		if !plan.Waiting && p.PickMove != nil {
			picker = p.PickMove
		}
		if plan.Waiting && p.PickWaiting != nil {
			picker = p.PickWaiting
		}
		picked, err := picker(task.Acting, person)
		if err != nil {
			return out, err
		}
		if picked != "" {
			out.Shared = &picked
		}
	}
	if out.choice, err = p.choiceOf(task, device, person); err != nil {
		return out, err
	}
	agent := ""
	if actor.KindOf(task.Acting) == actor.Agent {
		agent = task.Acting
	}
	out.Places, err = p.devices(agent, person, device, plan.Waiting, loggedIn)
	return out, err
}

// waitCause is the typed cause the supervisor keeps beside the task's wait, the one Task.waiting.cause shows; nil for none.
func (p Policy) waitCause(task *db.Task, person string) (*hold.Cause, error) {
	if task.Ended() {
		return nil, nil
	}
	if waits, err := db.TaskWaits(p.DB, task.ID); waits || err != nil {
		return nil, err
	}
	if p.Asked != nil {
		if asked, err := p.Asked(task.ID, person); asked || err != nil {
			return nil, err
		}
	}
	raw, found, err := db.Meta(p.DB, fmt.Sprintf("taskhold:%d", task.ID))
	if err != nil {
		return nil, err
	}
	var rec struct {
		Cause *hold.Cause `json:"cause"`
	}
	_ = json.Unmarshal([]byte(raw), &rec)
	if found || p.LiveHold == nil || actor.KindOf(task.Acting) != actor.Agent {
		return rec.Cause, nil
	}
	current, held, err := db.CurrentTask(p.DB, task.Acting)
	if err != nil || !held || current != task.ID {
		return nil, err
	}
	asking, err := db.CurrentTaskStillAsking(p.DB, task.Acting)
	if err != nil || !asking {
		return nil, err
	}
	return p.LiveHold(task.Acting).WaitCause(), nil
}

// devices is the machines offered to person for agent (its key, "" for a task no agent holds): theirs, those shared with them, and
// current, each with why it cannot take it. waiting is work not started yet, which a machine must be able to start.
func (p Policy) devices(agent, person, current string, waiting bool, loggedIn func(agent, person, node string) (bool, error)) ([]Place, error) {
	out := []Place{}
	nodes, err := team.NodesByJoin(p.DB)
	if err != nil {
		return out, err
	}
	for _, node := range []string{p.Self, current} {
		if node != "" && !slices.Contains(nodes, node) {
			nodes = append(nodes, node)
		}
	}
	for _, node := range nodes {
		share, err := p.ShareOf(node)
		if err != nil {
			if node != current {
				continue
			}
		} else if node != current && !share.Allows(person) {
			continue
		}
		shared := err == nil && share.Mode != config.ShareOff && share.Allows(person)
		in := false
		if agent != "" && loggedIn != nil {
			if in, err = loggedIn(agent, person, node); err != nil {
				return out, err
			}
		}
		unavailable, err := p.unavailable(agent, person, node, in, waiting)
		if err != nil {
			return out, err
		}
		out = append(out, Place{Node: node, Shared: shared, LoggedIn: in, UnavailableReason: unavailable})
	}
	return out, nil
}

func (p Policy) unavailable(agent, person, node string, loggedIn, waiting bool) (*string, error) {
	if why := p.Takes(node); !why.None() {
		label := why.Clause()
		if why.Kind == hold.DeviceOffline {
			label = "Offline"
		} else if why.Version == hold.VersionOlder {
			label = "Too old for new tasks"
		} else if why.Version == hold.VersionNewer {
			label = "Main computer needs an update"
		}
		return &label, nil
	}
	if p.WorkspaceWhy != nil {
		why, err := p.WorkspaceWhy(agent, node)
		if err != nil {
			return nil, err
		}
		if why != "" {
			label := "No copy of the workspace"
			return &label, nil
		}
	}
	if !waiting {
		return nil, nil
	}
	if p.RunWhy != nil {
		why, err := p.RunWhy(agent, person, node)
		if err != nil || why == "" {
			return nil, err
		}
		return &why, nil
	}
	if !loggedIn {
		label := "Not logged in"
		return &label, nil
	}
	return nil, nil
}
