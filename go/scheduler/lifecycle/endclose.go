package lifecycle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/addr"
)

var errEndModelRefused = errors.New("the model was refused")

// keepMoveAfterStart converts a superseding destination to the ordinary move waiting for this turn.
func (m *Manager) keepMoveAfterStart(q db.Q, end sessionstate.End, from string) error {
	if from == "" {
		from = m.Agents.CurrentAccount(q, end.Agent)
	}
	if from == end.NextAccount {
		if end.NextModel == "" {
			return nil
		}
		_, err := db.AddEvent(q, end.Agent, db.MoveFailedKind, db.KV{K: "to", V: end.NextAccount}, db.KV{K: "reason", V: "it had already started on that account"})
		return err
	}
	if err := db.SetSwitch(q, db.AccountSwitch{Agent: end.Agent, Cause: "forced", From: from, To: end.NextAccount, Phase: db.SwitchScheduled, Since: m.now()}); err != nil {
		return err
	}
	if err := db.SetMeta(q, db.MoveModelMeta(end.Agent), end.NextModel); err != nil {
		return err
	}
	return db.SetMeta(q, moveByKey(end.Agent), end.AskedBy)
}

func (m *Manager) terminalPresence(handle string) (bool, bool) {
	if reader, ok := m.Term.(interface{ TerminalPresence(string) (bool, bool) }); ok {
		return reader.TerminalPresence(handle)
	}
	return false, false
}

func (m *Manager) endStoppedStart(agent string, status SessionStatus) (bool, string) {
	session := status.SessionID
	if end := must(sessionstate.CurrentEnd(m.Q, agent)); session == "" && end != nil {
		session = end.SessionID
	}
	ok, why := m.endSession(agent, m.stoppedSession(agent, session), status, nil)
	// The close leaves the Stop as a start that will not be made: nothing else waits on it, and until it goes the agent reads as queued.
	if current := must(sessionstate.CurrentEnd(m.Q, agent)); ok && current != nil && current.Step == "starting" && current.Next == "nothing" {
		_, err := sessionstate.DeleteEnd(m.Q, *current)
		check(err)
	}
	return ok, why
}

// stoppedSession is the id of the session a Stop ends, asked once more of its launch when not known. With none the handoff record is
// taken instead; a Stop a person asked for never waits on that record, so its failure is only logged.
func (m *Manager) stoppedSession(agent, known string) string {
	if known != "" {
		return known
	}
	if named := must(db.LaunchSession(m.Q, agent)); named != "" {
		return named
	}
	record, err := db.GetHandoff(m.Q, agent)
	if err == nil && record == "" {
		var gaps []string
		if gaps, err = m.Handoff.Record(m.Q, agent, ""); len(gaps) > 0 {
			m.Log("  %s: stopped start with no session id (could not read %s)", agent, strings.Join(gaps, ", "))
		}
	}
	if err != nil {
		m.Log("  %s: no record of the stopped start: %v", agent, err)
	}
	return ""
}

func (m *Manager) prepareEndStart(agent string) (*sessionstate.End, string) {
	end := must(sessionstate.CurrentEnd(m.Q, agent))
	if end == nil || end.Step != "starting" || end.NextModel == "" || end.Applied != "" {
		return end, ""
	}
	if m.applyEndModel == nil {
		return nil, "the chosen model cannot be applied here"
	}
	why := ""
	applied, err := sessionstate.ApplyEndModel(m.Q, *end, func(q db.Q) ([]sessionstate.EndModelChange, error) {
		changes, said, err := m.applyEndModel(q, agent, end.NextModel, end.AskedBy)
		if err != nil {
			return nil, err
		}
		if said != "" {
			why = said
			return nil, errEndModelRefused
		}
		return changes, nil
	})
	if errors.Is(err, errEndModelRefused) {
		deleted := must(sessionstate.DeleteEnd(m.Q, *end))
		if deleted {
			m.moveFailed(agent, end.NextAccount, why)
		}
		return nil, why
	}
	check(err)
	if applied == nil {
		return nil, "the session end changed before the start"
	}
	return applied, ""
}

// stopStartingWake commits a person's stop without waiting for a start that owns the terminal.
func (m *Manager) stopStartingWake(agent, by string) (bool, error) {
	database, ok := m.Q.(*sql.DB)
	if !ok {
		return false, fmt.Errorf("stopping a start requires a database")
	}
	// With no end kept, a start is under way only for a reserved prompt or for work that waits: a lock held for anything else is no start.
	wake, err := db.WakeLaunchOf(m.Q, agent)
	if err != nil {
		return false, err
	}
	mayStart := wake != nil || m.waitingFor(agent)
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := sessionstate.CurrentEnd(tx, agent)
	if err != nil {
		return false, err
	}
	row, err := db.GetAgentState(tx, agent)
	if err != nil {
		return false, err
	}
	if current != nil && current.Step != "starting" && (current.Step != "ending" || current.PID == 0) {
		return false, nil
	}
	// A move only owed is no start; one whose launch is reserved is.
	idle := current == nil || wake == nil && row != nil && row.Closed() && current.OnlyNamesAccount()
	if idle && (row == nil || !row.Closed() || !mayStart) {
		return false, nil
	}
	if by == "" {
		by, err = addr.OwnerOf(tx, agent)
		if err != nil {
			return false, err
		}
	}
	requested := sessionstate.End{Agent: agent, ID: sessionstate.NewEndID(), Step: "starting", StepAt: m.now(), Why: "stop", AskedBy: by, Next: "nothing"}
	_, outcome, err := sessionstate.AskEnd(tx, requested, sessionstate.EndNow)
	if err != nil {
		return false, err
	}
	if outcome != sessionstate.EndBegan && outcome != sessionstate.EndChanged {
		return false, nil
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (m *Manager) stopStartingEnd(agent string, end sessionstate.End) string {
	if _, status := m.termSession(agent); status == "" {
		return m.stopUnopenedStart(agent, end)
	}
	if !must(sessionstate.EndStartedStop(m.Q, end, m.now())) {
		return "the session end changed while stopping the start"
	}
	st := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
	if ok, why := m.endStoppedStart(agent, st); !ok {
		return "the start was stopped; " + why
	}
	return "the start was stopped"
}

// stopUnopenedStart stops a start with no session seen yet: the terminal it was launched in, if any, is closed.
func (m *Manager) stopUnopenedStart(agent string, end sessionstate.End) string {
	handle := must(db.Terminal(m.Q, agent))
	if handle == "" || end.LaunchRev == 0 && !m.Delivery.SessionStillDrawn(handle) {
		_, err := sessionstate.DeleteEnd(m.Q, end)
		check(err)
		return "the start was stopped"
	}
	if !m.Term.Available() || !must(sessionstate.EndStartedStop(m.Q, end, m.now())) {
		return "the start is still running; waiting to end it"
	}
	current := must(sessionstate.CurrentEnd(m.Q, agent))
	if current == nil {
		return "the session end changed while stopping the start"
	}
	row := must(db.GetAgentState(m.Q, agent))
	resume := ""
	if row != nil {
		resume = row.ResumeSession.String
	}
	proof := must(sessionstate.KeepEndProcess(m.Q, *current, 0, 0, m.now()+OrphanGiveUpS, m.stoppedSession(agent, current.SessionID), handle, resume, ""))
	if proof == nil {
		return "the session end changed while stopping the start"
	}
	if closed, why := m.Term.CloseTerminal(handle); !closed {
		m.releaseClosingEnd(*proof)
		return "the start was stopped; " + why
	}
	row = must(db.GetAgentState(m.Q, agent))
	worktree := ""
	if row != nil {
		worktree = row.Worktree.String
	}
	check(sessionstate.Terminal(m.Q, agent, "", worktree))
	st := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
	if !m.finishClosedEnd(*proof, st) {
		return "the session end changed while stopping the start"
	}
	if left := must(sessionstate.CurrentEnd(m.Q, agent)); left != nil && left.Step == "starting" && left.Next == "nothing" {
		_, err := sessionstate.DeleteEnd(m.Q, *left)
		check(err)
	}
	return "the start was stopped"
}

// finishClosedEnd uses the process proof, but reads the winning next action inside the close transaction.
// The terminal lock is held by its caller until note cleanup is complete.
func (m *Manager) finishClosedEnd(proof sessionstate.End, st SessionStatus) bool {
	for {
		current := must(sessionstate.CurrentEnd(m.Q, proof.Agent))
		if current == nil || current.ID != proof.ID || current.Step != "ending" || current.PID != proof.PID || current.PIDStart != proof.PIDStart {
			return false
		}
		var plan parkPlan
		if current.Next == "wait" {
			if m.closePark == nil || m.closeParkIn == nil {
				return false
			}
			plan = m.closePark(*current)
		}
		var resume string
		_, won, err := sessionstate.CloseEnd(m.Q, *current, m.now(), plan.wake, plan.reason, plan.detail,
			func(q db.Q, end sessionstate.End) error {
				resume = end.ResumeSession
				var session any
				if st.SessionID != "" {
					session = st.SessionID
				}
				if _, err := db.AddEvent(q, end.Agent, "close", db.KV{K: "session", V: session}, db.KV{K: "ctx_pct", V: st.CtxPct}); err != nil {
					return err
				}
				if err := m.keepClosedConversation(q, end); err != nil {
					return err
				}
				return db.ClearCursor(q, "clear_owed:"+end.Agent)
			}, func(q db.Q, end sessionstate.End) error {
				return m.closeParkIn(q, end, plan)
			})
		check(err)
		if won {
			if m.Handoff != nil {
				m.Handoff.ClearNote(m.Q, proof.Agent)
			}
			if m.Log != nil {
				m.Log("  %s: session closed (resume %s)", proof.Agent, orUnknown(resume))
			}
			m.refreshParkedWall(proof.Agent, plan.reason, plan.wake)
			return true
		}
		// A newer wait needs new usage readings. A different proof can no longer be finished here.
		fresh := must(sessionstate.CurrentEnd(m.Q, proof.Agent))
		if fresh == nil || fresh.ID != proof.ID || fresh.PID != proof.PID || fresh.PIDStart != proof.PIDStart || fresh.Rev == current.Rev {
			return false
		}
	}
}

// keepClosedConversation forgets a conversation with no id to resume, or marks where a kept one was cut.
func (m *Manager) keepClosedConversation(q db.Q, end sessionstate.End) error {
	if end.ResumeSession == "" {
		if err := sessionstate.ForgetConversation(q, end.Agent); err != nil {
			return err
		}
		return db.SetCursor(q, RecordOwedKey(end.Agent), m.now())
	}
	if !keepsConversation(end.Why) {
		return nil
	}
	row, err := db.GetAgentState(q, end.Agent)
	if err != nil || row == nil {
		return err
	}
	return db.SetCursor(q, wallCutKey(end.Agent), row.ClosedAt.Int64)
}
