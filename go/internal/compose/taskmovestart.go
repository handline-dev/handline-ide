package compose

import (
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/taskmove"
)

// note asks agent, at its prompt, for its handoff note and is whether the move still waits for it.
func (p *taskMovePorts) note(agent string) bool {
	hold, _ := p.p.LC.Handoff.Hold(agent, "move", time.Now().Unix())
	return hold
}

// Started is whether the new session of a placed move's agent is up.
func (p *taskMovePorts) Started(plan taskmove.Plan) bool {
	held, ok := p.p.HeldPorts()
	return ok && p.p.LC != nil && held.Alive(plan.Agent)
}

// WillStart is whether anything is left that starts a session of the agent: work that wakes it.
func (p *taskMovePorts) WillStart(plan taskmove.Plan) bool {
	row, err := db.GetAgentState(p.p.db, plan.Agent)
	if err != nil || row == nil || p.p.LC == nil {
		return true
	}
	wakes, err := p.p.LC.Manager.WouldWake(row)
	return err != nil || wakes
}

func (p *taskMovePorts) CheckTarget(plan taskmove.Plan) error {
	return p.policy.CheckTarget(plan)
}
