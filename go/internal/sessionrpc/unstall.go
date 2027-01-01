package sessionrpc

import (
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/protocol/rpc"
)

// unstall is agent.unstall: a stalled agent goes to queued (Unstall); one that is not is refused with the action's own words. When the
// daemon then owes it a session, the call answers once that start has begun, or is refused with why it failed; the stall stays cleared.
func (e *Env) unstall(c *rpc.Conn, params map[string]any) (any, error) {
	return e.run(c, "agent.unstall", params, func(call Call, agent string) (map[string]any, error) {
		before, err := e.lastEventID()
		if err != nil {
			return nil, err
		}
		h := lock.TakeTerminal(e.Home, agent)
		if h == nil {
			return nil, rpc.Refused(addr.Ref(agent)+": "+TypingElsewhere, "terminal_lock", "")
		}
		row, err := db.GetAgentState(e.DB, agent)
		if err != nil {
			h.Release()
			return nil, err
		}
		if row != nil && row.State == states.Stalled && restartsStopped(verdict.ParseStuckKind(row.StopKind.String)) && row.Terminal.String != "" {
			const refused = false
			if e.Controls == nil {
				h.Release()
				return done(refused, "restart is unavailable", nil)
			}
			present, known := e.Controls.SessionPresent(agent)
			if !known {
				h.Release()
				return done(refused, "its session could not be checked; try again", nil)
			}
			if present {
				h.Release()
				return done(e.Controls.RestartStopped(call, agent, row))
			}
		}
		since := e.now().Unix()
		cleared, said, err := e.Unstall(agent)
		h.Release()
		if err != nil || !cleared || e.StartOwed == nil || !e.StartOwed(agent) {
			return done(err == nil && cleared, said, err)
		}
		var failed func() string
		if e.StartFailed != nil {
			failed = func() string { return e.StartFailed(agent, since) }
		}
		started, why, err := e.startOutcome(c, agent, before, failed)
		switch {
		case started:
			return done(acceptedCall, said+"; it has started", nil)
		case why == "" || err != nil:
			return done(acceptedCall, said+"; its start has not begun yet", nil)
		}
		return done(refusedCall, said+", but it did not start - "+why, nil)
	})
}

func restartsStopped(kind verdict.StuckKind) bool {
	return kind == verdict.StuckStuck || kind == verdict.StuckHandoff || kind == verdict.StuckModel
}
