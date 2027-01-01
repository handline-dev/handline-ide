package compose

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/tick"
)

// queueReasons is reads.Delivery over the lifecycle the parts hold: the three things a queued chat line's reason needs that the database does
// not. It holds no state of its own. Before Lifecycle has built the lifecycle it knows nothing and says so (no wall, no wake cause, no full
// account).
type queueReasons struct {
	p *Parts
	// launch, when set, answers the wake waits in place of the lifecycle's own launcher (Scoped).
	launch *lifecycle.Launcher
}

var _ reads.Delivery = queueReasons{}

// Delivery is the reads' view of why a queued line waits (daemon.Config.Delivery).
func (p *Parts) Delivery() reads.Delivery { return queueReasons{p: p} }

// Scoped is the delivery for one read that asks about many agents: its launcher reads the accounts' load once for all of them.
func (d queueReasons) Scoped() reads.Delivery {
	if d.p.LC == nil || d.p.LC.Launch == nil {
		return d
	}
	return queueReasons{p: d.p, launch: d.p.LC.Launch.Reading()}
}

// launcher is the one the wake waits are asked of: the scoped one when there is one.
func (d queueReasons) launcher() *lifecycle.Launcher {
	if d.launch != nil {
		return d.launch
	}
	return d.p.LC.Launch
}

// WallReason is why typing at the agent would only spend quota: the supervisor's own answer.
func (d queueReasons) WallReason(q db.Q, agent string, row *db.AgentState) (string, error) {
	if d.p.LC == nil {
		return "", nil
	}
	return d.p.LC.Env.WallReason(q, agent, row)
}

// MidTurn is whether the agent's session is in a turn now.
func (d queueReasons) MidTurn(agent string) bool { return d.p.midTurn(agent) }

// HasBackgroundWork is whether the agent's session, its turn over, still runs background work: the supervisor's own answer.
func (d queueReasons) HasBackgroundWork(q db.Q, agent string) (bool, error) {
	if d.p.LC == nil {
		return false, nil
	}
	return d.p.LC.Env.HasBackgroundWork(q, agent)
}

// ClosedWakeCause is what the next tick wakes a closed agent for: the lifecycle's one list.
func (d queueReasons) ClosedWakeCause(agent string, row *db.AgentState) (string, error) {
	if d.p.LC == nil {
		return "", nil
	}
	c, err := d.p.LC.Manager.ClosedWakeCause(agent, row)
	if err != nil || c == nil {
		return "", err
	}
	return c.What, nil
}

// AccountFull is the agent's account and how full its limit is, when it is at one.
func (d queueReasons) AccountFull(agent string) (string, int, bool) {
	if d.p.LC == nil || d.p.db == nil {
		return "", 0, false
	}
	acct, err := team.CurrentAccount(d.p.db, agent)
	if err != nil || acct == "" {
		return "", 0, false
	}
	wall := d.p.LC.usage.ReadAs(acct, agent).AtWall()
	if wall == nil {
		return acct, 0, false
	}
	return acct, wall.Pct, true
}

// Wall is the account that holds back a wake that is due: the lifecycle's wait for it, only while something is trying to wake the agent.
func (d queueReasons) Wall(q db.Q, agent string, row *db.AgentState) (*reads.Wall, error) {
	if d.p.LC == nil {
		return nil, nil
	}
	if yes, err := d.p.LC.Manager.WouldWake(row); err != nil || !yes {
		return nil, err
	}
	w := d.launcher().WakeWait(q, agent, row)
	if w == nil || w.Workspace != "" { // a workspace's cap is no account's wall: the queue reason says it
		return nil, nil
	}
	out := &reads.Wall{Account: w.Account, Assumed: w.Assumed}
	if !w.Slot {
		out.Clock = w.Reset
	}
	return out, nil
}

// ForgottenResolve is the supervisor's: the head request told and still open, with how long the agent has sat idle on it.
func (d queueReasons) ForgottenResolve(q db.Q, agent string, row *db.AgentState, now int64) (int64, int64, bool, error) {
	if d.p.LC == nil {
		return 0, 0, false, nil
	}
	f, err := d.p.LC.Env.ForgottenResolve(q, agent, row, now)
	if err != nil || f == nil {
		return 0, 0, false, err
	}
	return f.Head.ID, f.IdleS, true, nil
}

func (d queueReasons) StoppedTask(q db.Q, agent string, now int64) (int64, int64, error) {
	if d.p.LC == nil {
		return 0, 0, nil
	}
	stopped, err := d.p.LC.Env.StoppedOnTask(q, agent, now)
	if err != nil || stopped == nil {
		return 0, 0, err
	}
	return stopped.Task.ID, stopped.Since, nil
}

// FreshHeld is the supervisor's hold of a task for the fresh session that comes before it.
func (d queueReasons) FreshHeld(q db.Q, agent string, rid int64) (bool, error) {
	if d.p.LC == nil || d.p.LC.Env.FreshHeld == nil {
		return false, nil
	}
	return d.p.LC.Env.FreshHeld(q, agent, rid)
}

func (d queueReasons) BranchHeld(q db.Q, agent string, rid int64) string {
	if d.p.nodes == nil {
		return ""
	}
	const start = false
	return d.p.branchHold(Config{Nodes: d.p.nodes, Log: d.p.log}, start)(q, agent, rid)
}

// WakeWaitReason is the wording ps prints for a wake that is due and walled.
func (d queueReasons) WakeWaitReason(q db.Q, agent string, row *db.AgentState) (string, error) {
	if d.p.LC == nil {
		return "", nil
	}
	if yes, err := d.p.LC.Manager.WouldWake(row); err != nil || !yes {
		return "", err
	}
	return d.launcher().WakeWaitReason(q, agent, row), nil
}

// Trigger is what the policy tick would decide: the same reading, context limit and Evaluate it judges by. For an agent whose triggers do
// not apply, the wording ps prints for a wake that is due and walled.
func (d queueReasons) Trigger(q db.Q, agent string, row *db.AgentState, account string) (reads.Trigger, error) {
	if d.p.LC == nil {
		return reads.Trigger{}, nil
	}
	if !lifecycle.TriggersApply(row) {
		why, err := d.WakeWaitReason(q, agent, row)
		return reads.Trigger{Reason: why}, err
	}
	tu := tickUsage{p: d.p, u: d.p.LC.usage, roster: d.p.LC.roster}
	st := tu.ReadForAgent(agent, account)
	t := tick.Evaluate(st.ShortTrusted, st.TrustedCtxUsed, st.LongTrusted, tu.ContextLimit(agent, st.ModelID, st.ContextWindow))
	return reads.Trigger{Applies: true, Fired: t.Fired, Kind: t.Kind, Reason: t.Reason}, nil
}
