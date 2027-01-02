package sessionstate

import (
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/data/rowstate"
)

// Terminal records where an agent lives, its terminal ("" for none) and worktree; a new agent is IDLE.
func Terminal(q db.Q, agent, terminal, worktree string) error {
	return atomically(q, func(q db.Q) error {
		ok, err := allowed(q, agent, terminalRecorded)
		if err != nil || !ok {
			return err
		}
		_, err = q.Exec("INSERT INTO agent_state(agent, state, updated, terminal, worktree) VALUES(?,?,?,?,?) ON CONFLICT(agent) DO UPDATE SET terminal=excluded.terminal, worktree=excluded.worktree, updated=excluded.updated",
			agent, rowstate.Idle, db.Now(), db.NullStr(terminal), db.NullStr(worktree))
		if err != nil {
			return err
		}
		if err := unplace(q, agent, terminal); err != nil || terminal == "" {
			return err
		}
		return db.RecordTerminal(q, terminal, agent)
	})
}

// TerminalMoved renames agent's recorded terminal to handle; an agent with no row stays without one.
func TerminalMoved(q db.Q, agent, handle string) error {
	return atomically(q, func(q db.Q) error {
		ok, err := allowed(q, agent, terminalMoved)
		if err != nil || !ok {
			return err
		}
		if _, err := q.Exec("UPDATE agent_state SET terminal = NULLIF(?, '') WHERE agent = ?", handle, agent); err != nil {
			return err
		}
		return unplace(q, agent, handle)
	})
}

// unplace forgets the session agent had on a runner its terminal is no longer on, handle being the terminal it has now ("" for none).
// A handle on a runner keeps that runner's row, which its opening writes.
func unplace(q db.Q, agent, handle string) error {
	node, _, _ := term.OnRunner(handle)
	return nodesessions.Unplace(q, agent, node)
}

// Dropped is a session taken off its machine: its terminal goes, and so does the turn it was in.
func Dropped(q db.Q, agent, detail string) error {
	return atomically(q, func(q db.Q) error {
		if err := TerminalMoved(q, agent, ""); err != nil {
			return err
		}
		return endRunning(q, agent, detail, sessionDropped)
	})
}

// endRunning turns a RUNNING row IDLE, for a turn whose session is gone; any other row is left as it is.
func endRunning(q db.Q, agent, detail string, e event) error {
	row, err := db.GetAgentState(q, agent)
	if err != nil || row == nil {
		return err
	}
	result := decide(e, row)
	if result.refusal != "" {
		refuse(agent, result.refusal)
		return nil
	}
	if result.state == "" {
		return nil
	}
	return write(q, agent, result.state, 0, "", detail)
}

// Ended records that the session was closed, resume being how to get it back ("" for a new conversation). A turn it was in ends with
// it, for the reason detail gives.
func Ended(q db.Q, agent, resume, detail string) error {
	return atomically(q, func(q db.Q) error {
		if _, err := q.Exec("UPDATE agent_state SET closed_at = ?, resume_session = ?, updated = ? WHERE agent = ?", db.Now(), db.NullStr(resume), db.Now(), agent); err != nil {
			return err
		}
		return endRunning(q, agent, detail, sessionEnded)
	})
}

// MachineGone is a session whose machine cannot be reached: closed with nothing to resume, and IDLE whatever it was.
func MachineGone(q db.Q, agent, detail string) error {
	return atomically(q, func(q db.Q) error {
		if err := Ended(q, agent, "", detail); err != nil {
			return err
		}
		return change(q, agent, machineGone, 0, "", detail)
	})
}

// Up is a closed agent's session running again. Its new process was not asked for a note, and is told its queue afresh unless a tell
// was recorded after the close. An agent that is not closed is left as it is.
func Up(q db.Q, agent string) error {
	return atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil || row == nil {
			return err
		}
		result := decide(sessionUp, row)
		if result.refusal != "" {
			refuse(agent, result.refusal)
			return nil
		}
		if result.state != "" {
			if err := write(q, agent, result.state, 0, "", row.Detail.String); err != nil {
				return err
			}
		}
		if !row.Closed() {
			return nil
		}
		told, ok, err := db.CursorUpdated(q, "notify:"+agent)
		if err != nil {
			return err
		}
		if !ok || told <= row.ClosedAt.Int64 {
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
