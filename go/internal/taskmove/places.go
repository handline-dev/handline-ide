package taskmove

import (
	"encoding/json"
	"errors"
	"fmt"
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
	CanMove    bool    `json:"can_move"`
	WaitReason *string `json:"wait_reason"`
	Shared     *string `json:"shared"`
	Places     []Place `json:"places"`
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
			if json.Unmarshal([]byte(raw), &rec) == nil && rec.Why != "" {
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
	nodes, err := team.NodesByJoin(p.DB)
	if err != nil {
		return out, err
	}
	foundSource, foundSelf := false, false
	for _, node := range nodes {
		if node == device {
			foundSource = true
		}
		if node == p.Self {
			foundSelf = true
		}
	}
	if !foundSelf && p.Self != "" {
		nodes = append(nodes, p.Self)
		if device == p.Self {
			foundSource = true
		}
	}
	if !foundSource && device != "" {
		nodes = append(nodes, device)
	}
	for _, node := range nodes {
		share, err := p.ShareOf(node)
		if err != nil {
			if node != device {
				continue
			}
		} else if node != device && !share.Allows(person) {
			continue
		}
		shared := err == nil && share.Mode != config.ShareOff && share.Allows(person)
		in := false
		if actor.KindOf(task.Acting) == actor.Agent && loggedIn != nil {
			in, err = loggedIn(task.Acting, person, node)
			if err != nil {
				return out, err
			}
		}
		unavailable, err := p.unavailable(task.Acting, person, node, in, plan.Waiting)
		if err != nil {
			return out, err
		}
		out.Places = append(out.Places, Place{Node: node, Shared: shared, LoggedIn: in, UnavailableReason: unavailable})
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
