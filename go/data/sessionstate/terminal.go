package sessionstate

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
)

// Terminal records where an agent lives, its terminal ("" for none) and worktree; a new agent is IDLE.
func Terminal(q db.Q, agent, terminal, worktree string) error {
	_, err := q.Exec("INSERT INTO agent_state(agent, state, updated, terminal, worktree) VALUES(?,?,?,?,?) ON CONFLICT(agent) DO UPDATE SET terminal=excluded.terminal, worktree=excluded.worktree, updated=excluded.updated",
		agent, rowstate.Idle, db.Now(), db.NullStr(terminal), db.NullStr(worktree))
	if err != nil || terminal == "" {
		return err
	}
	return db.RecordTerminal(q, terminal, agent)
}

// TerminalMoved renames agent's recorded terminal to handle; an agent with no row stays without one.
func TerminalMoved(q db.Q, agent, handle string) error {
	_, err := q.Exec("UPDATE agent_state SET terminal = NULLIF(?, '') WHERE agent = ?", handle, agent)
	return err
}

// Dropped is a session taken off its machine: its terminal goes, and so does the turn it was in.
func Dropped(q db.Q, agent, detail string) error {
	return atomically(q, func(q db.Q) error {
		if err := TerminalMoved(q, agent, ""); err != nil {
			return err
		}
		return endRunning(q, agent, detail)
	})
}

// endRunning turns a RUNNING row IDLE, for a turn whose session is gone; any other row is left as it is.
func endRunning(q db.Q, agent, detail string) error {
	_, err := q.Exec("UPDATE agent_state SET state = ?, wake_at = NULL, park_reason = NULL, detail = ?, updated = ? WHERE agent = ? AND state = ?",
		rowstate.Idle, db.NullStr(detail), db.Now(), agent, rowstate.Running)
	return err
}

// Ended records that the session was closed, resume being how to get it back ("" for a new conversation). A turn it was in ends with
// it, for the reason detail gives.
func Ended(q db.Q, agent, resume, detail string) error {
	return atomically(q, func(q db.Q) error {
		if _, err := q.Exec("UPDATE agent_state SET closed_at = ?, resume_session = ?, updated = ? WHERE agent = ?", db.Now(), db.NullStr(resume), db.Now(), agent); err != nil {
			return err
		}
		return endRunning(q, agent, detail)
	})
}

// MachineGone is a session whose machine cannot be reached: closed with nothing to resume, and IDLE whatever it was.
func MachineGone(q db.Q, agent, detail string) error {
	return atomically(q, func(q db.Q) error {
		if err := Ended(q, agent, "", detail); err != nil {
			return err
		}
		return idle(q, agent, detail)
	})
}

// Up is a closed agent's session running again. Its new process was not asked for a note, and is told its queue afresh unless a tell
// was recorded after the close. An agent that is not closed is left as it is.
func Up(q db.Q, agent string) error {
	return atomically(q, func(q db.Q) error {
		var closed sql.NullInt64
		err := q.QueryRow("SELECT closed_at FROM agent_state WHERE agent = ?", agent).Scan(&closed)
		if errors.Is(err, sql.ErrNoRows) || err == nil && closed.Int64 == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		told, ok, err := db.CursorUpdated(q, "notify:"+agent)
		if err != nil {
			return err
		}
		if !ok || told <= closed.Int64 {
			if err := db.ForgetTold(q, agent); err != nil {
				return err
			}
		}
		if err := db.ClearNoteWait(q, agent); err != nil {
			return err
		}
		_, err = q.Exec("UPDATE agent_state SET closed_at = NULL, resume_session = NULL, updated = ? WHERE agent = ?", db.Now(), agent)
		return err
	})
}

// ForgetConversation lets go of the session a closed agent's wake would resume; it stays closed since when it closed.
func ForgetConversation(q db.Q, agent string) error { return setResume(q, agent, "") }

func setResume(q db.Q, agent, session string) error {
	_, err := q.Exec("UPDATE agent_state SET resume_session = ?, updated = ? WHERE agent = ?", db.NullStr(session), db.Now(), agent)
	return err
}

// AccountRemoved lets go of the conversations kept under the folder of a removed account.
func AccountRemoved(q db.Q, account string) error {
	_, err := q.Exec("UPDATE agent_state SET resume_session = NULL WHERE account = ?", account)
	return err
}
