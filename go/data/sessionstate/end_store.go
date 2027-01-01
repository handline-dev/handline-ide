package sessionstate

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
)

// CurrentEnd reads the end under way, or nil when there is none.
func CurrentEnd(q db.Q, agent string) (*End, error) {
	end, err := scanEnd(q.QueryRow("SELECT "+endColumns+" FROM session_ends WHERE agent = ?", agent))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return end, err
}

// InsertEnd reserves an end identity; callers pair it with the corresponding state transition.
func InsertEnd(q db.Q, requested End) (bool, error) {
	result, err := q.Exec(`INSERT INTO session_ends(agent, id, rev, step, step_at, deadline, why, asked_by, next, next_until,
		session_id, terminal) VALUES(?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(agent) DO NOTHING`,
		requested.Agent, requested.ID, requested.Step, requested.StepAt, requested.Deadline, requested.Why, requested.AskedBy,
		requested.Next, requested.NextUntil, requested.SessionID, requested.Terminal)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// DeleteEnd removes only the revision a caller observed.
func DeleteEnd(q db.Q, end End) (bool, error) {
	result, err := q.Exec("DELETE FROM session_ends WHERE agent = ? AND id = ? AND rev = ?", end.Agent, end.ID, end.Rev)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// Ends reads the ends recovery must claim, oldest first.
func Ends(q db.Q) ([]End, error) {
	rows, err := q.Query("SELECT " + endColumns + " FROM session_ends ORDER BY step_at, agent")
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
