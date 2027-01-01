package compose

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/workcopy"
)

// A waiting task's move closes no session: it pins the copy its record already has.

func (p *taskMovePorts) drainWaiting(plan taskmove.Plan, pin func() error) (func(), error) {
	if err := p.mover.Passed(plan, taskmove.HandedOff); err != nil {
		return nil, err
	}
	if plan.Move.WaitingCurrent {
		if !p.placer.HoldAgent(plan.Agent, "the task is moving") {
			return nil, moveRefused("the task or its workspace is moving already")
		}
		if p.placer.Picking(plan.Agent) || team.HasTerminal(p.p.db, plan.Agent) {
			p.placer.Unhold(plan.Agent)
			return nil, moveFailure("its helper is still starting", "the helper is starting; try again")
		}
	}
	unlock := workcopy.LockTask(plan.Move.Task)
	release := func() {
		unlock()
		if plan.Move.WaitingCurrent {
			p.placer.Unhold(plan.Agent)
		}
	}
	return release, pin()
}

func (p *taskMovePorts) pinWaiting(plan taskmove.Plan) (string, error) {
	row, err := workrefs.CurrentRow(p.p.db, plan.Move.Task)
	if err != nil {
		return "", err
	}
	if !plan.SourceOffline && row.ReportedSHA != "" && row.ReportedSHA != row.SHA {
		if plan.Move.From == p.reg.Self {
			return "", moveFailure("its latest commit hasn't been copied yet", "the reported commit has not been copied yet")
		}
		row, err = p.remoteSource(plan)
		if err != nil {
			return "", err
		}
		if why := p.reg.WireWhy(plan.Move.From, runner.WireExactWork, "copy the task's reported commit"); why != "" {
			return "", moveRefused(why)
		}
		if err := p.p.workPull(p.cfg).PullExactLocked(row); err != nil {
			return "", notCopied(err)
		}
	}
	unstarted, err := workrefs.Unstarted(p.p.db, plan.Move.Task, plan.Move.Claim)
	if err != nil || unstarted && row.SHA == "" && row.ReportedSHA == "" {
		if err != nil {
			return "", err
		}
		return p.waitingEditNote(plan), nil
	}
	return fmt.Sprintf("Moved from %s to %s. Uncommitted edits stay on %s.", p.reg.NodeName(plan.Move.From), p.reg.NodeName(plan.Move.To), p.reg.NodeName(plan.Move.From)), nil
}

func (p *taskMovePorts) waitingEditNote(plan taskmove.Plan) string {
	pin, owed, err := workrefs.PinOwed(p.p.db, plan.Move.Task)
	if err != nil || !owed || pin.Edits == "" {
		return ""
	}
	_, original, ok := workrefs.ParseEditsRef(pin.EditsRef)
	if !ok {
		return ""
	}
	move, found, err := actions.TaskMoveForClaim(p.p.db, plan.Move.Task, original)
	if err != nil || !found {
		return ""
	}
	index := strings.Index(move.Said, "Uncommitted edits")
	if index < 0 {
		return ""
	}
	return fmt.Sprintf("Moved from %s to %s. %s", p.reg.NodeName(plan.Move.From), p.reg.NodeName(plan.Move.To), move.Said[index:])
}
