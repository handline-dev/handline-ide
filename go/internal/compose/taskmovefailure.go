package compose

import (
	"errors"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// closeForMove closes agent's idle session as the tick does, its refusal in the words a move keeps.
func (p *taskMovePorts) closeForMove(agent string) error {
	acct, _ := team.CurrentAccount(p.p.db, agent)
	status := tickUsage{p: p.p, u: p.p.LC.usage, roster: p.p.LC.roster}.ReadForAgent(agent, acct)
	ok, why, cause, err := p.p.LC.Manager.CloseAgentCause(agent, sessionOf(status), lifecycle.CloseOpts{})
	switch {
	case err != nil:
		return &taskwrites.MoveFailure{Said: taskmove.SaidNotEnded, Err: err}
	case ok:
		return nil
	}
	return moveFailure(closeSaid(cause), why)
}

// closeSaid is a move's words for why its agent's session was left open.
func closeSaid(cause lifecycle.CloseCause) string {
	switch cause {
	case lifecycle.CloseNoSessionID:
		return "its conversation couldn't be saved"
	case lifecycle.CloseWorking:
		return taskmove.SaidWorking
	case lifecycle.CloseDialog:
		return "a dialog is open in its terminal"
	case lifecycle.CloseBackground:
		return "its background work is still running"
	}
	return taskmove.SaidNotEnded
}

func moveFailure(said, why string) error {
	return &taskwrites.MoveFailure{Said: said, Err: errors.New(why)}
}

// moveRefused is a failure whose own words read well to its person.
func moveRefused(why string) error { return moveFailure(why, why) }

func notCopied(err error) error {
	return &taskwrites.MoveFailure{Said: "its latest commit couldn't be copied", Err: err}
}
