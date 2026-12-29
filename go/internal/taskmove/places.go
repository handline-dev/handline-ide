package taskmove

import (
	"errors"
	"strconv"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// Place is a machine that can be shown in a task's Run on menu.
type Place struct {
	Node     string `json:"node"`
	Shared   bool   `json:"shared"`
	LoggedIn bool   `json:"logged_in"`
}

// Places is the task's move eligibility and the machines available to its reader.
type Places struct {
	CanMove bool    `json:"can_move"`
	Shared  *string `json:"shared"`
	Places  []Place `json:"places"`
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
	_, err = p.Source(Request{Task: taskID, Person: person, From: task.Device.String})
	if err != nil {
		var refusal *rpc.Error
		if !errors.As(err, &refusal) {
			return out, err
		}
	} else {
		_, running, err := actions.RunningOf(p.DB, actions.KindTaskMove, "t"+strconv.FormatInt(taskID, 10))
		if err != nil {
			return out, err
		}
		out.CanMove = !running
	}
	if actor.KindOf(task.Acting) == actor.Agent {
		picked, err := p.PickFor(task.Acting, person)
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
		if node == task.Device.String {
			foundSource = true
		}
		if node == p.Self {
			foundSelf = true
		}
	}
	if !foundSelf && p.Self != "" {
		nodes = append(nodes, p.Self)
	}
	if !foundSource && task.Device.String != "" {
		nodes = append(nodes, task.Device.String)
	}
	for _, node := range nodes {
		share, err := p.ShareOf(node)
		if err != nil {
			if node != task.Device.String {
				continue
			}
		} else if node != task.Device.String && (!share.Allows(person) || !p.Takes(node).None()) {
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
		out.Places = append(out.Places, Place{Node: node, Shared: shared, LoggedIn: in})
	}
	return out, nil
}
