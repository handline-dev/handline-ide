package lifecycle

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/supervisor"
)

type wakeMoveRecord struct {
	From, To, Trigger, Reason string
}

// wakePromptPath starts with the agent and a dot: the main computer hands a runner only a prompt named so.
func wakePromptPath(home, agent, id string) string {
	return filepath.Join(home, "wake", agent+"."+id+".txt")
}

func (m *Manager) writeReservedWakePrompt(launch db.WakeLaunch, text string) (string, error) {
	path := wakePromptPath(m.Home, launch.Agent, launch.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(addr.RenderFor(m.Q, launch.Agent, text)), 0o644)
}

// beginWakeLaunch reserves the exact selected work before touching a person's request store.
// withdrawn says the selected request ceased to be queued and selection should be repeated.
func (m *Manager) beginWakeLaunch(agent string, end *sessionstate.End, selection *supervisor.WakeSelection, move *wakeMoveRecord) (launch *db.WakeLaunch, withdrawn bool, err error) {
	ids := make([]int64, 0)
	launch = &db.WakeLaunch{Agent: agent, ID: rand.Text(), At: m.now()}
	if selection != nil {
		if selection.Request != nil {
			launch.Request = selection.Request.ID
			launch.ShownBefore = selection.ShownBefore
		}
		for _, notice := range selection.Notices {
			ids = append(ids, notice.ID)
		}
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, false, err
	}
	launch.Notices = string(encoded)
	if move != nil {
		encoded, err = json.Marshal(move)
		if err != nil {
			return nil, false, err
		}
		launch.Moved = string(encoded)
	}
	kept, err := sessionstate.BeginWakeLaunch(m.Q, *launch, end)
	if err != nil || !kept {
		return nil, false, err
	}
	if launch.Request != 0 {
		marked, err := db.MarkDelivered(m.Q, launch.Request)
		if err != nil {
			return nil, false, err
		}
		if !marked {
			_, err := db.DeleteWakeLaunch(m.Q, agent, launch.ID)
			return nil, true, err
		}
	}
	return launch, false, nil
}

// finishWakeLaunch commits the board side of a session that took this attempt.
// Its caller holds the terminal lock and has proved which prepared launch is open.
func (m *Manager) finishWakeLaunch(agent, id, session, resumed, account string) (finished, stop bool, err error) {
	launch, err := db.WakeLaunchOf(m.Q, agent)
	if err != nil || launch == nil || launch.ID != id {
		return false, false, err
	}
	_, _, _, _, found, newest, err := db.WakePrepared(m.Q, agent, id)
	if err != nil || !found || !newest {
		return false, false, err
	}
	notices, move, err := decodeWakeLaunch(*launch)
	if err != nil {
		return false, false, err
	}
	database, ok := m.Q.(*sql.DB)
	if !ok {
		return false, false, fmt.Errorf("wake finish requires a database")
	}
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return false, false, err
	}
	defer func() { _ = tx.Rollback() }()
	identity, _, resumes, _, found, newest, err := db.WakePrepared(tx, agent, id)
	if err != nil || !found || !newest {
		return false, false, err
	}
	// The launch's name as of this commit: one that arrived since the caller read it would otherwise be missed by both.
	told, err := db.SessionForLaunch(tx, agent, identity, resumes)
	if err != nil {
		return false, false, err
	}
	recorded, err := m.recordWakeStart(tx, *launch, notices, move, session, resumed, told)
	if err != nil || !recorded {
		return false, false, err
	}
	stop, err = m.completeWakeEnd(tx, agent, session, account)
	if err != nil {
		return false, false, err
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	m.Delivery.WakeTyped(launch.Request)
	if launch.Moved != "" {
		m.Agents.MeasureBegin(m.Q, agent, move.To)
	}
	if err := os.Remove(wakePromptPath(m.Home, agent, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		m.Log("  %s: could not remove the settled wake prompt: %v", agent, err)
	}
	return true, stop, nil
}

func decodeWakeLaunch(launch db.WakeLaunch) (notices []int64, move wakeMoveRecord, err error) {
	if err := json.Unmarshal([]byte(launch.Notices), &notices); err != nil {
		return nil, move, err
	}
	if launch.Moved != "" {
		err = json.Unmarshal([]byte(launch.Moved), &move)
	}
	return notices, move, err
}

// recordWakeStart writes what the session took and drops the reservation; false when another finish dropped it first.
func (m *Manager) recordWakeStart(q db.Q, launch db.WakeLaunch, notices []int64, move wakeMoveRecord, session, resumed, told string) (bool, error) {
	agent := launch.Agent
	if launch.Request != 0 {
		if err := db.MarkTyped(q, launch.Request, session); err != nil {
			return false, err
		}
	}
	if err := db.MarkNoticesShown(q, notices, session); err != nil {
		return false, err
	}
	deleted, err := db.DeleteWakeLaunch(q, agent, launch.ID)
	if err != nil || !deleted {
		return false, err
	}
	if err := sessionstate.Up(q, agent); err != nil {
		return false, err
	}
	if err := m.Delivery.RecordWakeTold(q, agent, launch.Request, told); err != nil {
		return false, err
	}
	if launch.Moved != "" {
		record, err := db.GetHandoff(q, agent)
		if err != nil {
			return false, err
		}
		if _, err := db.AddEvent(q, agent, "moved_account", db.KV{K: "from", V: move.From}, db.KV{K: "to", V: move.To}, db.KV{K: "trigger", V: move.Trigger}, db.KV{K: "reason", V: move.Reason}, db.KV{K: "resumed", V: resumed != ""}, db.KV{K: "note_written", V: handoff.NoteOf(record) != ""}); err != nil {
			return false, err
		}
	}
	_, err = db.AddEvent(q, agent, "wake", db.KV{K: "resumed_session", V: nilIfEmpty(resumed)})
	return err == nil, err
}

// completeWakeEnd finishes the end the started session answers; stop says a person asked to stop it meanwhile.
func (m *Manager) completeWakeEnd(q db.Q, agent, session, account string) (stop bool, err error) {
	end, err := sessionstate.CurrentEnd(q, agent)
	if err != nil {
		return false, err
	}
	if end == nil || end.Next != "nothing" {
		if err := db.ClearHandoff(q, agent); err != nil {
			return false, err
		}
		if err := db.ClearCursor(q, wallCutKey(agent)); err != nil {
			return false, err
		}
	}
	var launched *sessionstate.End
	if end != nil && end.Next != "nothing" && end.LaunchRev != 0 && end.LaunchRev == end.Rev {
		launched = end
	}
	return sessionstate.CompleteEndStart(q, agent, launched, m.now(), func(q db.Q, current sessionstate.End) error {
		return m.keepMoveAfterStart(q, current, account)
	}, session)
}

// returnWakeLaunch gives a prompt back when no session took it. The caller holds the terminal lock.
func (m *Manager) returnWakeLaunch(agent, id string) error {
	launch, err := db.WakeLaunchOf(m.Q, agent)
	if err != nil || launch == nil || launch.ID != id {
		return err
	}
	if launch.Request != 0 && !launch.ShownBefore {
		if err := db.ClearDelivered(m.Q, launch.Request); err != nil {
			return err
		}
	}
	deleted, err := db.DeleteWakeLaunch(m.Q, agent, id)
	if err != nil || !deleted {
		return err
	}
	if err := os.Remove(wakePromptPath(m.Home, agent, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// settleWakeLaunch checks one attempt under the terminal lock. Pending is true when evidence is unavailable or a startup screen remains.
func (m *Manager) settleWakeLaunch(agent string) (pending, stop bool, err error) {
	launch, err := db.WakeLaunchOf(m.Q, agent)
	if err != nil || launch == nil {
		return false, false, err
	}
	row, err := db.GetAgentState(m.Q, agent)
	if err != nil {
		return false, false, err
	}
	handle := ""
	if row != nil {
		handle = row.Terminal.String
	}
	present, status, unknown := m.reservedSession(agent, handle)
	if unknown {
		return true, false, nil
	}
	identity, _, resumes, launchedAccount, found, newest, err := db.WakePrepared(m.Q, agent, launch.ID)
	if err != nil {
		return false, false, err
	}
	if !found {
		return false, false, m.returnWakeLaunch(agent, launch.ID)
	}
	if launchedAccount == "" {
		return true, false, nil
	}
	if newest && present {
		blocker := m.Term.ScreenBlocker(handle)
		if m.Term.TrustPromptShowing(handle) || blocker != nil && (blocker.Kind == term.Modal || blocker.Kind == term.Unreadable) {
			if status != "" && !m.Term.TrustPromptShowing(handle) {
				return true, false, nil // a session is up behind the dialog: a stop ends it as any other once it can be read
			}
			stopped, err := m.stopAtStartupScreen(agent, handle, launch.ID)
			return !stopped, false, err
		}
	}
	session, err := db.SessionForLaunch(m.Q, agent, identity, resumes)
	if err != nil {
		return false, false, err
	}
	if newest && status != "" && (handle == "" || present) {
		finished, stop, err := m.finishWakeLaunch(agent, launch.ID, session, resumes, launchedAccount)
		return !finished, stop, err
	}
	return false, false, m.settleUnseenLaunch(*launch, session, launchedAccount)
}

// reservedSession is what is known of the session a reserved launch was to start; unknown says to ask again later.
func (m *Manager) reservedSession(agent, handle string) (present bool, status string, unknown bool) {
	if handle != "" {
		var known bool
		present, known = m.terminalPresence(handle)
		if !known {
			return false, "", true
		}
	}
	if _, _, remote := term.OnRunner(handle); remote {
		if !present {
			return false, "", false
		}
		open, known := m.Delivery.SessionOnScreen(handle)
		if open {
			status = "open"
		}
		return present, status, !known
	}
	if m.TermRun == nil {
		return false, "", true
	}
	pid, state, _ := m.termSessionDetail(agent)
	return present, state, state == "unknown" && pid == 0
}

// settleUnseenLaunch ends a reservation with no session up: done when its transcript shows the prompt, else the prompt is given back.
func (m *Manager) settleUnseenLaunch(launch db.WakeLaunch, session, account string) error {
	shown, err := m.Delivery.WakeShown(m.Q, launch.Request, session, account)
	if err != nil {
		return err
	}
	if !shown {
		return m.returnWakeLaunch(launch.Agent, launch.ID)
	}
	var notices []int64
	if err := json.Unmarshal([]byte(launch.Notices), &notices); err != nil {
		return err
	}
	if err := db.MarkSeenLanded(m.Q, launch.Request); err != nil {
		return err
	}
	if err := db.MarkNoticesShown(m.Q, notices, session); err != nil {
		return err
	}
	deleted, err := db.DeleteWakeLaunch(m.Q, launch.Agent, launch.ID)
	if err != nil || !deleted {
		return err
	}
	if err := os.Remove(wakePromptPath(m.Home, launch.Agent, launch.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// stopAtStartupScreen ends a start held at a screen nobody may answer when a person asked to stop it; whether it did.
func (m *Manager) stopAtStartupScreen(agent, handle, id string) (bool, error) {
	end, err := sessionstate.CurrentEnd(m.Q, agent)
	if err != nil || end == nil || end.Why != "stop" || end.Next != "nothing" {
		return false, err
	}
	if closed, why := m.Term.CloseTerminal(handle); !closed {
		m.Log("  %s: the start was not stopped yet: %s", agent, why)
		return false, nil
	}
	row, err := db.GetAgentState(m.Q, agent)
	if err != nil || row == nil {
		return false, err
	}
	if err := sessionstate.Terminal(m.Q, agent, "", row.Worktree.String); err != nil {
		return false, err
	}
	if err := m.returnWakeLaunch(agent, id); err != nil {
		return false, err
	}
	_, err = sessionstate.DeleteEnd(m.Q, *end)
	return err == nil, err
}

// SettleWakeLaunches settles attempts whose terminal is free, leaving unavailable evidence for the next tick. One that cannot be
// settled is logged and holds up no other agent.
func (m *Manager) SettleWakeLaunches() error {
	launches, err := db.WakeLaunches(m.Q)
	if err != nil {
		return err
	}
	for _, launch := range launches {
		if err := m.settleFreeWake(launch.Agent); err != nil {
			m.Log("  %s: its start was not settled: %v", launch.Agent, err)
		}
	}
	return nil
}

func (m *Manager) settleFreeWake(agent string) (err error) {
	release, ok := m.Typing.TakeTerminal(agent)
	if !ok {
		return nil
	}
	defer release()
	defer catch(&err)
	_, stop, err := m.settleWakeLaunch(agent)
	if err == nil && stop {
		m.endStoppedStart(agent, m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent)))
	}
	return err
}

// settleBeforeAction runs after taking the terminal and before using the session's handoff or end.
func (m *Manager) settleBeforeAction(agent string) (string, error) {
	pending, stop, err := m.settleWakeLaunch(agent)
	if err != nil {
		return "", err
	}
	if pending {
		return "its previous start is still being settled", nil
	}
	if stop {
		status := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
		m.endStoppedStart(agent, status)
		return "its previous start was stopped", nil
	}
	return "", nil
}
