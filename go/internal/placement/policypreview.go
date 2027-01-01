package placement

import (
	"context"
	"slices"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/hold"
)

// PolicyMove is a session on a device other than its prospective placement.
type PolicyMove struct {
	Agent string  `json:"agent"`
	To    *string `json:"to"`
}

// PreviewOwnTasks evaluates the normal placement list with one hypothetical setting, without writing it.
func (p *Placer) PreviewOwnTasks(person, node, value string) ([]PolicyMove, error) {
	agents, err := team.AgentsOfPerson(context.Background(), p.DB, person)
	if err != nil {
		return nil, err
	}
	moves := []PolicyMove{}
	for _, agent := range agents {
		if !team.HasTerminal(p.DB, agent) {
			continue
		}
		picked, err := team.AgentDevicePick(p.DB, agent)
		if err != nil {
			return nil, err
		}
		if picked != "" {
			continue
		}
		at, err := team.SessionNodeOf(p.DB, agent)
		if err != nil {
			return nil, err
		}
		if at == "" {
			at = p.Reg.Self
		}
		n, found, err := p.baseNeed(agent)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		n.task, n.assigner, n.machine = 0, person, n.home
		n.policyNode, n.policyValue, n.helper = node, value, true
		n.wait = hold.Reason{}
		n = p.choose(n)
		p.mu.Lock()
		why := p.lacks(n)
		p.mu.Unlock()
		if !why.None() {
			list, _ := p.candidates(n)
			if slices.ContainsFunc(list, func(candidate candidate) bool { return candidate.node == at }) {
				continue
			}
		}
		if why.None() && n.machine == at {
			continue
		}
		move := PolicyMove{Agent: agent}
		if why.None() {
			move.To = &n.machine
		}
		moves = append(moves, move)
	}
	return moves, nil
}
