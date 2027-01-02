package lifecycle

import (
	"errors"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/addr"
)

const (
	terminalHeld    = true
	terminalFree    = false
	forceDegraded   = true
	retainOutcome   = false
	fromRecovery    = true
	fromLiveHandoff = false
	handoffCleared  = true
	noRetry         = false
	retriesSoon     = true
	sessionOpen     = false
	pastFitTest     = true
	withinFit       = false
)

func (v *Mover) handoffRequest(agent string, trigger HandoffTrigger, session, terminal string) sessionstate.End {
	by := trigger.By
	if by == "" {
		by = "daemon"
	}
	next := "wait"
	now := v.M.now()
	return sessionstate.End{Agent: agent, ID: sessionstate.NewEndID(), Step: "saving_note", StepAt: now, Deadline: now + states.HandoffDeadlineS,
		Why: trigger.Kind, AskedBy: by, Next: next, SessionID: session, Terminal: terminal}
}

// prepareMoveEnd keeps the destination before the terminal is closed or a closed session is started.
func (v *Mover) prepareMoveEnd(agent, why, by, account string, closed bool, held *sessionstate.End) *sessionstate.End {
	m := v.M
	end := held
	if end == nil {
		end = must(sessionstate.CurrentEnd(m.Q, agent))
	}
	if end == nil {
		step := "ending"
		if closed {
			step = "starting"
		}
		if by == "" {
			by = "daemon"
		}
		session := ""
		if !closed { // a closed agent has no session this end closes
			session = m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent)).SessionID
		}
		requested := sessionstate.End{Agent: agent, ID: sessionstate.NewEndID(), Step: step, StepAt: m.now(), Deadline: m.now() + states.HandoffDeadlineS, Why: why, AskedBy: by, Next: "fresh", NextAccount: account, SessionID: session, Terminal: must(db.Terminal(m.Q, agent))}
		var err error
		end, _, err = sessionstate.AskEnd(m.Q, requested, sessionstate.EndNow)
		check(err)
		if end != nil && end.NextAccount == account {
			return end
		}
		return nil
	}
	return must(sessionstate.PlanEndMove(m.Q, *end, account, end.NextModel))
}

// owesOnlyMove is whether end is a closed agent's owed move with no launch of it under way: no session to stop or end.
func owesOnlyMove(q db.Q, row *db.AgentState, end sessionstate.End) bool {
	return row != nil && row.Closed() && end.OnlyNamesAccount() && must(db.WakeLaunchOf(q, end.Agent)) == nil
}

// stopHandoffForClose is called with the terminal held: a person's stop takes the end from a pending capture.
func (m *Manager) stopHandoffForClose(agent, by string) (bool, string) {
	current := must(sessionstate.CurrentEnd(m.Q, agent))
	if current == nil || owesOnlyMove(m.Q, must(db.GetAgentState(m.Q, agent)), *current) { // an owed move stays owed
		return true, ""
	}
	if by == "" {
		by = must(addr.OwnerOf(m.Q, agent))
	}
	requested := sessionstate.End{Agent: agent, ID: sessionstate.NewEndID(), Step: current.Step, StepAt: m.now(), Why: "stop", AskedBy: by, Next: "nothing"}
	end := must(sessionstate.ReplaceEnd(m.Q, *current, requested))
	if end == nil {
		return false, "the session end changed: try again"
	}
	if end.Step == "ending" {
		if end.PID != 0 {
			return false, "its last session is still ending"
		}
		return true, ""
	}
	if end.Step == "starting" {
		said := m.stopStartingEnd(agent, *end)
		if said != "the start was stopped" {
			return false, said
		}
		return true, ""
	}
	mark := must(db.EventMark(m.Q))
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return false, "the session changed: try again"
	}
	finished, err := sessionstate.FinishHandoffEnd(m.Q, *end, sessionstate.HandoffFinish{Observed: row, HookMark: mark, AllowRunning: true, ForceDegraded: true, History: "stopped by a person", Work: func(q db.Q) error {
		return sessionstate.HandoffEnded(q, agent, "stopped by a person")
	}})
	check(err)
	if !finished {
		return false, "the session end changed: try again"
	}
	return true, ""
}

func (v *Mover) endStillCurrent(expected sessionstate.End) bool {
	current := must(sessionstate.CurrentEnd(v.M.Q, expected.Agent))
	if current == nil || current.ID != expected.ID || current.Rev != expected.Rev {
		return false
	}
	row := must(db.GetAgentState(v.M.Q, expected.Agent))
	return row != nil && (row.Terminal.String == expected.Terminal || row.Terminal.String == "" && (row.Closed() || expected.Step == "ending" || v.M.stillEnding(expected.Agent)))
}

func (v *Mover) finishWithoutPark(end sessionstate.End, detail string, forceDegraded bool, work func(db.Q) error) bool {
	finish := sessionstate.HandoffFinish{ForceDegraded: forceDegraded, History: detail, Work: work}
	if work != nil {
		finish.HookMark = must(db.EventMark(v.M.Q))
		finish.Observed = must(db.GetAgentState(v.M.Q, end.Agent))
		if finish.Observed == nil {
			return false
		}
	}
	finished, err := sessionstate.FinishHandoffEnd(v.M.Q, end, finish)
	check(err)
	return finished
}

// captureEnd gathers the record outside the transaction, then commits it only for the revision that asked for it.
func (v *Mover) captureEnd(end sessionstate.End) (*sessionstate.End, bool) {
	return v.M.captureHandoffEnd(end)
}

func (m *Manager) captureHandoffEnd(end sessionstate.End) (*sessionstate.End, bool) {
	mark := must(db.EventMark(m.Q))
	observed := must(db.GetAgentState(m.Q, end.Agent))
	text, missing, ask, err := m.Handoff.CaptureForEnd(m.Q, end.Agent, "")
	check(err)
	stale := errors.New("session changed while capturing its handoff")
	why := ""
	if len(missing) != 0 {
		why = "could not read " + strings.Join(missing, ", ")
	}
	advanced, err := sessionstate.AdvanceEnd(m.Q, end, "ending", m.now(), end.Deadline, &why, func(q db.Q) error {
		row, err := db.GetAgentState(q, end.Agent)
		if err != nil {
			return err
		}
		if row == nil || observed == nil || *row != *observed {
			return stale
		}
		if changed, err := db.HookAfter(q, end.Agent, mark); err != nil {
			return err
		} else if changed {
			return stale
		}
		if err := m.Handoff.Keep(q, end.Agent, text, ask); err != nil {
			return err
		}
		if why != "" {
			_, _, err := sessionstate.Failed(q, end.Agent, sessionstate.Cause{Kind: verdict.StuckHandoff, What: HandoffStall, Why: why})
			return err
		}
		return nil
	})
	if errors.Is(err, stale) {
		return nil, false
	}
	check(err)
	if advanced != nil && why != "" {
		m.Log("  %s: handoff degraded (%s)", end.Agent, why)
		if m.RefreshView != nil {
			m.RefreshView(end.Agent)
		}
	}
	return advanced, why == ""
}

// archiveEnd is retryable: it reads the committed record, and an archive failure never blocks the next session.
func (v *Mover) archiveEnd(agent string) {
	m := v.M
	if err := m.Handoff.Flush(agent); err != nil {
		v.log("  %s: recent memory was not brought from its runner: %v", agent, err)
	}
	record := must(db.GetHandoff(m.Q, agent))
	if err := m.Handoff.Archive(m.Q, agent, record); err != nil {
		v.log("  %s: handoff archive could not be written: %v", agent, err)
	}
}
