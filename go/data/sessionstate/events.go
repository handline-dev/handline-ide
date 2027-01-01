package sessionstate

import (
	"fmt"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
)

// Registered is an agent seen for the first time.
func Registered(q db.Q, agent string) error {
	return change(q, agent, registered, 0, "", "registered, first seen")
}

// RegisterIfMissing reports whether registration created the row.
func RegisterIfMissing(q db.Q, agent string) (created bool, err error) {
	err = atomically(q, func(tx db.Q) error {
		row, err := db.GetAgentState(tx, agent)
		if err != nil || row != nil {
			return err
		}
		if err := Registered(tx, agent); err != nil {
			return err
		}
		created = true
		return nil
	})
	return created, err
}

// Removed drops the row of an agent that is gone from the team.
func Removed(q db.Q, agent string) error {
	_, err := q.Exec("DELETE FROM agent_state WHERE agent = ?", agent)
	return err
}

// WakeDue is a wake time reached: unreached says something has not reached the agent. It returns the
// state written: QUEUED is waiting to start, which an open session never is.
func WakeDue(q db.Q, agent, when string, expected *db.AgentState, unreached bool) (string, error) {
	var state string
	err := atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil {
			return err
		}
		if (row == nil) != (expected == nil) || row != nil && (row.State != expected.State || row.WakeAt != expected.WakeAt || row.ParkReason != expected.ParkReason) {
			refuse(agent, "wake changed")
			return nil
		}
		_, open := row.Session()
		e := wakeWithoutWork
		if unreached {
			e = wakeWithWork
		}
		result := decide(e, row)
		if result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		state = result.state
		if !open && !unreached {
			when += "; no requests waiting"
		}
		return write(q, agent, state, 0, "", when)
	})
	return state, err
}

// TurnStarted records a prompt only if it did not precede the session's close.
func TurnStarted(q db.Q, agent string, at int64) error {
	return atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil {
			return err
		}
		result := decideAt(promptTaken, row, at)
		if result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		if result.state == "" {
			return nil
		}
		return write(q, agent, result.state, 0, "", "working")
	})
}

// ToolUsed records a tool call from the agent's own turn when its session is not being moved or closed.
func ToolUsed(q db.Q, agent string) error {
	return atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil || row == nil {
			return err
		}
		result := decide(toolUsed, row)
		if result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		return write(q, agent, result.state, 0, "", "working")
	})
}

// Three things that happened and leave the agent IDLE for the reason detail gives: a turn is over, a handoff is over with the agent
// neither parked nor moved, and what held a stalled agent is over.
func HandoffEnded(q db.Q, agent, detail string) error {
	_, err := EndHandoffIf(q, agent, detail)
	return err
}
func EndHandoffIf(q db.Q, agent, detail string) (ended bool, err error) {
	err = atomically(q, func(tx db.Q) error {
		row, err := db.GetAgentState(tx, agent)
		if err != nil || row == nil || decide(handoffEnded, row).refusal != "" {
			return err
		}
		if err := write(tx, agent, rowstate.Idle, 0, "", detail); err != nil {
			return err
		}
		ended = true
		return nil
	})
	return ended, err
}
func StallLifted(q db.Q, agent, detail string) error {
	return change(q, agent, stallLifted, 0, "", detail)
}

func TurnEnded(q db.Q, agent, detail string) error {
	return TurnEndedAt(q, agent, detail, 0)
}

// TurnEndedAt rejects a turn end from a session that closed after that hook was sent.
func TurnEndedAt(q db.Q, agent, detail string, at int64) error {
	return atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil {
			return err
		}
		if result := decideAt(turnEnded, row, at); result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		return idle(q, agent, detail)
	})
}

// HandoffStarted is a handoff under way; why is its trigger.
func HandoffStarted(q db.Q, agent, why string) error {
	return change(q, agent, handoffBegun, 0, "", why)
}

// HandoffTimedOut is a handoff past its deadline, tried again at retryAt.
func HandoffTimedOut(q db.Q, agent string, retryAt int64, detail string) error {
	return change(q, agent, handoffTimedOut, retryAt, "", detail)
}

// ExpireHandoff closes the observed handoff and applies its failure in one transaction.
func ExpireHandoff(q db.Q, handoff db.HandoffRow, retryAt int64, what string) (outcome string, tries int64, err error) {
	err = atomically(q, func(tx db.Q) error {
		closed, err := db.ExpireHandoff(tx, handoff)
		if err != nil || !closed {
			return err
		}
		row, err := db.GetAgentState(tx, handoff.Agent)
		if err != nil {
			return err
		}
		if decide(handoffTimedOut, row).refusal != "" {
			outcome = "running"
			return nil
		}
		why := fmt.Sprintf("handoff timed out at step '%s'", handoff.Step)
		stopped, _, err := Failed(tx, handoff.Agent, Cause{Kind: verdict.StuckHandoff, What: what, Why: why})
		if err != nil {
			return err
		}
		if stopped.StopNeeded() {
			outcome = rowstate.Stalled
			tries = stopped.StopTries
			return nil
		}
		if stopped.State == rowstate.Stalled {
			outcome = "stalled"
			return nil
		}
		if err := HandoffTimedOut(tx, handoff.Agent, retryAt, why); err != nil {
			return err
		}
		outcome = rowstate.Degraded
		return nil
	})
	return outcome, tries, err
}

// HandedOff is a handoff recorded and its session let go until wakeAt, for reason.
func HandedOff(q db.Q, agent string, wakeAt int64, reason verdict.ParkReason, detail string) error {
	return change(q, agent, handoffCompleted, wakeAt, string(reason), detail)
}

// MoveStarted is a handed off agent about to start on another account.
func MoveStarted(q db.Q, agent, detail string) error {
	return change(q, agent, moveBegun, 0, string(verdict.ParkMoving), detail)
}

// Moved is that start tried. An agent whose new session is already in a turn is left as it is; moved is false for it, and for an agent
// with no row.
func Moved(q db.Q, agent, detail string) (moved bool, err error) {
	err = atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil || row == nil {
			return err
		}
		result := decide(moveLanded, row)
		if result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		if err := write(q, agent, result.state, 0, "", detail); err != nil {
			return err
		}
		moved = true
		return nil
	})
	return moved, err
}

// MoveEndsWait brings forward the wake of an agent waiting for its account's limit to reset: moved, it waits for that reset no more.
func MoveEndsWait(q db.Q, agent, detail string, now int64) error {
	return atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil || row == nil {
			return err
		}
		result := decide(moveWaitEnded, row)
		if result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		if verdict.ParseParkReason(row.ParkReason.String) != verdict.ParkWall || row.WakeAt.Int64 <= now {
			return nil
		}
		return write(q, agent, row.State, now, string(verdict.ParkMoving), detail)
	})
}

// SwitchFailed puts back the wait of an agent whose start on another account did not take: before is its row as the switch found it,
// whose conversation a closed agent keeps.
func SwitchFailed(q db.Q, before, observed *db.AgentState) (restored bool, err error) {
	err = atomically(q, func(q db.Q) error {
		current, err := db.GetAgentState(q, before.Agent)
		if err != nil || current == nil {
			return err
		}
		if observed == nil || *current != *observed {
			refuse(before.Agent, "state changed during switch")
			return nil
		}
		_, currentOpen := current.Session()
		if currentOpen {
			if *current == *before {
				restored = true
				return nil
			}
			refuse(before.Agent, "a session is open after the switch")
			return nil
		}
		result := decide(switchFailed, current)
		if result.refusal != "" {
			refuse(before.Agent, result.refusal)
			return err
		}
		if err := write(q, before.Agent, before.State, before.WakeAt.Int64, before.ParkReason.String, before.Detail.String); err != nil {
			return err
		}
		restored = true
		if before.Closed() && before.ResumeSession.String != "" {
			return setResume(q, before.Agent, before.ResumeSession.String)
		}
		return nil
	})
	return restored, err
}
