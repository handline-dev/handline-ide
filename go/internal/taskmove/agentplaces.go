package taskmove

import (
	"strconv"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/jsontext"
)

// choice is what a menu's check and its Automatic row say: whether a person chose the device the work is on, what Automatic means now
// and whether edits not committed may stay there if it moves.
type choice struct {
	Chosen    bool    `json:"chosen"`
	Automatic *string `json:"automatic"`
	EditsStay bool    `json:"edits_may_stay"`
}

// AgentPlaces is an agent's devices as its chat offers them.
type AgentPlaces struct {
	Current *string `json:"current"`
	Picked  *string `json:"picked"`
	choice
	CanMove    bool           `json:"can_move"`
	Places     []Place        `json:"places"`
	LastAction map[string]any `json:"last_action,omitempty"`
}

// start is Policy.Automatic, none when the policy has none.
func (p Policy) start(agent string, task int64, person string) (string, error) {
	if p.Automatic == nil {
		return "", nil
	}
	return p.Automatic(agent, task, person)
}

// startFor is start for the person task runs for, else for person.
func (p Policy) startFor(task *db.Task, person string) (string, error) {
	of := task.RunAs.String
	if of == "" {
		var err error
		if of, err = addr.OwnerOf(p.DB, task.Acting); err != nil {
			return "", err
		}
	}
	if of != "" {
		person = of
	}
	return p.start(task.Acting, task.ID, person)
}

// choiceOf is the choice for task, on device, as person's task menu draws it.
func (p Policy) choiceOf(task *db.Task, device, person string) (choice, error) {
	var out choice
	if actor.KindOf(task.Acting) != actor.Agent {
		return out, nil
	}
	auto, err := db.TaskDeviceAuto(p.DB, task.ID)
	if err != nil {
		return out, err
	}
	pick, err := team.AgentDevicePick(p.DB, task.Acting)
	if err != nil {
		return out, err
	}
	out.Chosen = device != "" && (task.DeviceBy.String != "" || pick == device && !auto)
	unstarted, err := workrefs.Unstarted(p.DB, task.ID, task.Claim)
	if err != nil {
		return out, err
	}
	gone, err := p.Gone(device)
	if err != nil {
		return out, err
	}
	now := device
	if unstarted || gone || device == "" {
		if now, err = p.startFor(task, person); err != nil {
			return out, err
		}
	}
	out.Automatic = jsontext.OrNull(now)
	if !unstarted {
		out.EditsStay, err = p.hasFolder(task.Acting)
	}
	return out, err
}

// hasFolder is whether agent has a worktree, where edits not committed are.
func (p Policy) hasFolder(agent string) (bool, error) {
	state, err := db.GetAgentState(p.DB, agent)
	return err == nil && state != nil && state.Worktree.String != "", err
}

// ListAgentPlaces is agent's devices as person reads them.
func (p Policy) ListAgentPlaces(agent, person string, loggedIn func(agent, person, node string) (bool, error)) (AgentPlaces, error) {
	out := AgentPlaces{Places: []Place{}}
	of, task, err := p.Holding(agent)
	if err != nil {
		return out, err
	}
	current := p.Current(agent)
	pick, err := team.AgentDevicePick(p.DB, agent)
	if err != nil {
		return out, err
	}
	out.Current, out.Picked = jsontext.OrNull(current), jsontext.OrNull(pick)
	var id int64
	auto := false
	if task != nil {
		id = task.ID
		if auto, err = db.TaskDeviceAuto(p.DB, id); err != nil {
			return out, err
		}
	}
	out.Chosen = current != "" && (pick == current && !auto || task != nil && task.Device.String == current && task.DeviceBy.String != "")
	gone, err := p.Gone(current)
	if err != nil {
		return out, err
	}
	started := team.HasTerminal(p.DB, agent)
	if task != nil {
		unstarted, err := workrefs.Unstarted(p.DB, task.ID, task.Claim)
		if err != nil {
			return out, err
		}
		started = !unstarted
	}
	now := current
	if !started || gone || current == "" {
		if now, err = p.start(agent, id, of); err != nil {
			return out, err
		}
	}
	out.Automatic = jsontext.OrNull(now)
	if started {
		if out.EditsStay, err = p.hasFolder(agent); err != nil {
			return out, err
		}
	}
	if out.Places, err = p.devices(agent, person, current, task == nil || !started, loggedIn); err != nil {
		return out, err
	}
	last, found, err := DeviceMove(p.DB, agent, id)
	if err != nil {
		return out, err
	}
	if found {
		out.LastAction = last.Listed()
	}
	running := found && last.State == actions.Running
	out.CanMove = person == of && !running
	return out, nil
}

// DeviceMove is the newest move of agent's device that is not dismissed: its own, or that of task (0 for none) it holds.
func DeviceMove(q db.Q, agent string, task int64) (actions.Row, bool, error) {
	last, found, err := actions.LastOf(q, agent, actions.KindAgentDeviceMove)
	if err != nil || task == 0 {
		return last, found, err
	}
	of, held, err := actions.LastOf(q, "t"+strconv.FormatInt(task, 10), actions.KindTaskMove)
	if err != nil || !held || !of.VisibleToHolder(agent) || found && last.ID > of.ID {
		return last, found, err
	}
	return of, true, nil
}
