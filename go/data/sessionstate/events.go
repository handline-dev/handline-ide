package sessionstate

import (
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
)

// Registered is an agent seen for the first time.
func Registered(q db.Q, agent string) error { return idle(q, agent, "registered, first seen") }

// Removed drops the row of an agent that is gone from the team.
func Removed(q db.Q, agent string) error {
	_, err := q.Exec("DELETE FROM agent_state WHERE agent = ?", agent)
	return err
}

// WakeDue is a wake time reached: open says a session is in the pane, unreached that something has not reached the agent. It returns the
// state written: QUEUED is waiting to start, which an open session never is.
func WakeDue(q db.Q, agent, when string, open, unreached bool) (string, error) {
	switch {
	case open:
		return rowstate.Idle, idle(q, agent, when)
	case unreached:
		return rowstate.Queued, write(q, agent, rowstate.Queued, 0, "", when)
	}
	return rowstate.Idle, idle(q, agent, when+"; no requests waiting")
}

// TurnStarted is a prompt taken.
func TurnStarted(q db.Q, agent string) error {
	return write(q, agent, rowstate.Running, 0, "", "working")
}

// Three things that happened and leave the agent IDLE for the reason detail gives: a turn is over, a handoff is over with the agent
// neither parked nor moved, and what held a stalled agent is over.
var TurnEnded, HandoffEnded, StallLifted = idle, idle, idle

// HandoffStarted is a handoff under way; why is its trigger.
func HandoffStarted(q db.Q, agent, why string) error {
	return write(q, agent, rowstate.Handoff, 0, "", why)
}

// HandoffTimedOut is a handoff past its deadline, tried again at retryAt.
func HandoffTimedOut(q db.Q, agent string, retryAt int64, detail string) error {
	return write(q, agent, rowstate.Degraded, retryAt, "", detail)
}

// HandedOff is a handoff recorded and its session let go until wakeAt, for reason.
func HandedOff(q db.Q, agent string, wakeAt int64, reason verdict.ParkReason, detail string) error {
	return write(q, agent, rowstate.Parked, wakeAt, string(reason), detail)
}

// MoveStarted is a handed off agent about to start on another account.
func MoveStarted(q db.Q, agent, detail string) error {
	return write(q, agent, rowstate.Queued, 0, string(verdict.ParkMoving), detail)
}

// Moved is that start tried. An agent whose new session is already in a turn is left as it is; moved is false for it, and for an agent
// with no row.
func Moved(q db.Q, agent, detail string) (moved bool, err error) {
	res, err := q.Exec("UPDATE agent_state SET state = ?, wake_at = NULL, detail = ?, updated = ?, park_reason = NULL WHERE agent = ? AND state != ?",
		rowstate.Queued, db.NullStr(detail), db.Now(), agent, rowstate.Running)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// MoveEndsWait brings forward the wake of an agent waiting for its account's limit to reset: moved, it waits for that reset no more.
func MoveEndsWait(q db.Q, agent, state, detail string, now int64) error {
	return write(q, agent, state, now, string(verdict.ParkMoving), detail)
}

// SwitchFailed puts back the wait of an agent whose start on another account did not take: before is its row as the switch found it,
// whose conversation a closed agent keeps.
func SwitchFailed(q db.Q, before *db.AgentState) error {
	return atomically(q, func(q db.Q) error {
		if err := write(q, before.Agent, before.State, before.WakeAt.Int64, before.ParkReason.String, before.Detail.String); err != nil {
			return err
		}
		if before.Closed() && before.ResumeSession.String != "" {
			return setResume(q, before.Agent, before.ResumeSession.String)
		}
		return nil
	})
}
