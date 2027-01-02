package sessionstate

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
)

// HandoffDeadlineS is how long after an end began its handoff note is waited for.
const HandoffDeadlineS = 90

// EndModelChange holds one raw roster value changed for a pending launch.
type EndModelChange struct {
	ID     int64   `json:"id"`
	Column string  `json:"column"`
	Was    *string `json:"was"`
	Now    *string `json:"now"`
}

// WriteModelValue puts one roster value back. data/team, which owns that table and lies above this package, sets it.
var WriteModelValue func(q db.Q, id int64, column string, value *string) error

// ModelValue reads the roster value change names, nil when the row keeps none of its own.
func ModelValue(q db.Q, change EndModelChange) (*string, error) {
	var value sql.NullString
	var err error
	switch change.Column {
	case "model":
		err = q.QueryRow("SELECT model FROM agents WHERE id=?", change.ID).Scan(&value)
	case "vendor":
		err = q.QueryRow("SELECT vendor FROM agents WHERE id=?", change.ID).Scan(&value)
	case "effort":
		err = q.QueryRow("SELECT effort FROM agents WHERE id=?", change.ID).Scan(&value)
	case "account":
		err = q.QueryRow("SELECT account FROM agents WHERE id=?", change.ID).Scan(&value)
	default:
		return nil, fmt.Errorf("invalid model change column %q", change.Column)
	}
	if err != nil || !value.Valid {
		return nil, err
	}
	return &value.String, nil
}

func sameModelValue(left, right *string) bool {
	return left == nil && right == nil || left != nil && right != nil && *left == *right
}

// restoreEndModel preserves a later settings edit: either every applied value still matches or none is restored.
func restoreEndModel(q db.Q, end End) error {
	if end.Applied == "" {
		return nil
	}
	var changes []EndModelChange
	if err := json.Unmarshal([]byte(end.Applied), &changes); err != nil {
		return err
	}
	for _, change := range changes {
		value, err := ModelValue(q, change)
		if err != nil {
			return err
		}
		if !sameModelValue(value, change.Now) {
			return nil
		}
	}
	if len(changes) != 0 && WriteModelValue == nil {
		return errors.New("no roster writer to put a model back")
	}
	for _, change := range changes {
		if err := WriteModelValue(q, change.ID, change.Column, change.Was); err != nil {
			return err
		}
	}
	return nil
}

// WithoutEndModel reads through the same restoration as a replacement, then rolls the temporary change back.
func WithoutEndModel(q db.Q, observed End, read func(db.Q) error) error {
	begin, ok := q.(interface{ Begin() (*sql.Tx, error) })
	if !ok {
		return fmt.Errorf("model projection requires a database handle")
	}
	tx, err := begin.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := CurrentEnd(tx, observed.Agent)
	if err != nil || current == nil || current.ID != observed.ID {
		return err
	}
	if err := restoreEndModel(tx, *current); err != nil {
		return err
	}
	return read(tx)
}

// ApplyEndModel writes the roster and its undo record under the decision revision, once.
func ApplyEndModel(q db.Q, observed End, apply func(db.Q) ([]EndModelChange, error)) (end *End, err error) {
	err = atomically(q, func(tx db.Q) error {
		current, err := CurrentEnd(tx, observed.Agent)
		if err != nil || current == nil || current.ID != observed.ID || current.Rev != observed.Rev || current.Step != "starting" {
			return err
		}
		if current.NextModel == "" || current.Applied != "" {
			end = current
			return nil
		}
		changes, err := apply(tx)
		if err != nil {
			return err
		}
		if changes == nil {
			changes = []EndModelChange{}
		}
		encoded, err := json.Marshal(changes)
		if err != nil {
			return err
		}
		result, err := tx.Exec("UPDATE session_ends SET applied=? WHERE agent=? AND id=? AND rev=? AND step='starting'", string(encoded), current.Agent, current.ID, current.Rev)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		current.Applied = string(encoded)
		end = current
		return nil
	})
	return end, err
}

// MarkEndLaunch fences each launch to the decision for which it was prepared.
func MarkEndLaunch(q db.Q, end End) (bool, error) {
	result, err := q.Exec("UPDATE session_ends SET launch_rev=rev WHERE agent=? AND id=? AND rev=? AND step='starting'", end.Agent, end.ID, end.Rev)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// BeginWakeLaunch records a prompt and fences its end in the same board transaction.
func BeginWakeLaunch(q db.Q, launch db.WakeLaunch, end *End) (kept bool, err error) {
	lost := errors.New("wake launch lost its claim")
	err = atomically(q, func(tx db.Q) error {
		fenced, err := fenceWakeLaunch(tx, launch.Agent, end)
		if err != nil {
			return err
		}
		if !fenced {
			return lost
		}
		kept, err = db.KeepWakeLaunch(tx, launch)
		if err != nil {
			return err
		}
		if !kept {
			return lost
		}
		return nil
	})
	if errors.Is(err, lost) {
		return false, nil
	}
	return kept, err
}

// fenceWakeLaunch marks the end a launch is for, or proves there is still none; false when the decision changed.
func fenceWakeLaunch(q db.Q, agent string, end *End) (bool, error) {
	if end != nil {
		return MarkEndLaunch(q, *end)
	}
	current, err := CurrentEnd(q, agent)
	return current == nil, err
}
