package sessionstate

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// NewEndID names an end before its first durable step.
func NewEndID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// CurrentEnd reads the end under way, or nil when there is none; a settings switch only booked is none (BookedSwitch).
func CurrentEnd(q db.Q, agent string) (*End, error) {
	return endWhere(q, agent, "NOT "+db.BookedSwitchSQL)
}

// endWhere is the agent's end row matching where.
func endWhere(q db.Q, agent string, where sqltext.SQL) (*End, error) {
	end, err := scanEnd(q.QueryRow(string("SELECT "+endColumns+" FROM session_ends WHERE agent = ? AND "+where), agent))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return end, err
}

// InsertEnd reserves an end identity; callers pair it with the corresponding state transition.
func InsertEnd(q db.Q, requested End) (bool, error) {
	began := requested.Began
	if began == 0 {
		began = requested.StepAt
	}
	result, err := q.Exec(`INSERT INTO session_ends(agent, id, rev, step, step_at, deadline, why, asked_by, next,
		session_id, terminal, pid, pid_start, start, next_account, next_device, next_model, resume_session, began, cut_off, applied, launch_rev) VALUES(?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(agent) DO NOTHING`,
		requested.Agent, requested.ID, requested.Step, requested.StepAt, requested.Deadline, requested.Why, requested.AskedBy,
		requested.Next, requested.SessionID, requested.Terminal, requested.PID, requested.PIDStart, requested.Start, requested.NextAccount, requested.NextDevice, requested.NextModel, requested.ResumeSession, began, requested.CutOff, requested.Applied, requested.LaunchRev)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// DeleteEnd removes only the revision a caller observed.
func DeleteEnd(q db.Q, end End) (deleted bool, err error) {
	err = atomically(q, func(tx db.Q) error {
		current, err := endWhere(tx, end.Agent, "1=1")
		if err != nil || current == nil || current.ID != end.ID || current.Rev != end.Rev || current.PID != 0 {
			return err
		}
		if err := restoreEndModel(tx, *current); err != nil {
			return err
		}
		result, err := tx.Exec("DELETE FROM session_ends WHERE agent = ? AND id = ? AND rev = ? AND pid = 0", end.Agent, end.ID, end.Rev)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		deleted = count == 1
		if err != nil || !deleted || current.Step != "starting" {
			return err
		}
		// The queued word said a start was coming, and now none is.
		return change(tx, end.Agent, startDropped, 0, "", "no session is starting")
	})
	return deleted, err
}

// Ends reads the ends recovery must claim, oldest first.
func Ends(q db.Q) ([]End, error) {
	rows, err := q.Query("SELECT " + endColumns + " FROM session_ends WHERE NOT " + db.BookedSwitchSQL + " ORDER BY step_at, agent")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ends []End
	for rows.Next() {
		end, err := scanEnd(rows)
		if err != nil {
			return nil, err
		}
		ends = append(ends, *end)
	}
	return ends, rows.Err()
}
