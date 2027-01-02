// Package sessiontest puts a test's agent in the state it starts from, whatever the events that would lead there. Only tests import it.
package sessiontest

import (
	"fmt"
	"os"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/store"
)

// Set writes the agent's state; wakeAt 0 and detail "" write NULL, and the park reason is cleared.
func Set(q db.Q, agent, state string, wakeAt int64, detail string) error {
	return Park(q, agent, state, wakeAt, "", detail)
}

// Park is Set with a park reason. A stall counts what was written before it as seen, as a real one does.
func Park(q db.Q, agent, state string, wakeAt int64, reason, detail string) error {
	var wake any
	if wakeAt != 0 {
		wake = wakeAt
	}
	_, err := q.Exec("INSERT INTO agent_state(agent, state, wake_at, detail, updated, park_reason) VALUES(?,?,?,NULLIF(?, ''),?,NULLIF(?, '')) ON CONFLICT(agent) DO UPDATE SET state=excluded.state, wake_at=excluded.wake_at, detail=excluded.detail, updated=excluded.updated, park_reason=excluded.park_reason",
		agent, state, wake, detail, db.Now(), reason)
	if err != nil || state != rowstate.Stalled {
		return err
	}
	newest, err := store.NewestRequest(q)
	if err != nil {
		return err
	}
	return db.SetCursor(q, db.UnstallCursor(agent), newest)
}

// Close records the session as closed now with resume to get it back, leaving the state.
func Close(q db.Q, agent, resume string) error {
	_, err := q.Exec("UPDATE agent_state SET closed_at = ?, resume_session = NULLIF(?, ''), updated = ? WHERE agent = ?", db.Now(), resume, db.Now(), agent)
	return err
}

// Resume sets the session a closed agent's wake resumes.
func Resume(q db.Q, agent, session string) error {
	_, err := q.Exec("UPDATE agent_state SET resume_session = NULLIF(?, ''), updated = ? WHERE agent = ?", session, db.Now(), agent)
	return err
}

// Handoff starts a handoff fixture without changing the session word.
func Handoff(q db.Q, id, agent, session, kind string, deadline int64) error {
	terminal, err := db.Terminal(q, agent)
	if err != nil {
		return err
	}
	inserted, err := sessionstate.InsertEnd(q, sessionstate.End{Agent: agent, ID: id, Step: "saving_note", StepAt: db.Now(), Began: deadline - sessionstate.HandoffDeadlineS, Deadline: deadline, Why: kind, AskedBy: "daemon", Next: "wait", SessionID: session, Terminal: terminal})
	if err == nil && !inserted {
		return fmt.Errorf("end already exists for %s", agent)
	}
	return err
}

// FinishHandoff ends a handoff fixture and writes its history.
func FinishHandoff(q db.Q, id, state string) error {
	var agent, session, kind string
	var deadline int64
	if err := q.QueryRow("SELECT agent, session_id, why, deadline FROM session_ends WHERE id = ?", id).Scan(&agent, &session, &kind, &deadline); err != nil {
		return err
	}
	end, err := sessionstate.CurrentEnd(q, agent)
	if err != nil || end == nil {
		return err
	}
	if _, err := sessionstate.DeleteEnd(q, *end); err != nil {
		return err
	}
	return db.FinishedHandoff(q, id, agent, session, kind, deadline, state, "")
}

// TakeWake does what a session does on taking its wake prompt: it records the prepared launch and removes the prompt file.
func TakeWake(q db.Q, agent, prompt, launch, resumes, account string) {
	wake, err := db.WakeLaunchOf(q, agent)
	if err != nil || wake == nil {
		return
	}
	_, _ = db.AddEvent(q, agent, db.SessionPreparedKind, db.KV{K: "wake", V: wake.ID}, db.KV{K: "launch", V: launch}, db.KV{K: "resumes", V: resumes}, db.KV{K: "account", V: account})
	_ = os.Remove(prompt)
}
