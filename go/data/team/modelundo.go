package team

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
)

func init() { sessionstate.WriteModelValue = writeModelValue }

// writeModelValue puts back one value a pending launch's model had changed.
func writeModelValue(q db.Q, id int64, column string, value *string) (err error) {
	switch column {
	case "model":
		_, err = q.Exec("UPDATE agents SET model=? WHERE id=?", value, id)
	case "vendor":
		// A seat with no tool of its own follows its agent's again, with who set its own forgotten.
		if value == nil {
			if _, err := ClearToolOwn(q, actor.Key(actor.Agent, id)); err != nil {
				return err
			}
		}
		_, err = q.Exec("UPDATE agents SET vendor=? WHERE id=?", value, id)
	case "effort":
		_, err = q.Exec("UPDATE agents SET effort=? WHERE id=?", value, id)
	case "account":
		_, err = q.Exec("UPDATE agents SET account=? WHERE id=?", value, id)
	default:
		err = fmt.Errorf("invalid model change column %q", column)
	}
	return err
}

var modelColumns = [...]string{"model", "vendor", "effort", "account"}

func readModelValues(q db.Q, id int64) (values [len(modelColumns)]*string, err error) {
	for i, column := range modelColumns {
		if values[i], err = sessionstate.ModelValue(q, sessionstate.EndModelChange{ID: id, Column: column}); err != nil {
			return values, err
		}
	}
	return values, nil
}

// ModelChanges runs write and answers what it changed of the agent's tool, model, effort and pin, on its own row and, for a seat, its
// agent's: what puts them back.
func ModelChanges(q db.Q, agent string, write func() error) ([]sessionstate.EndModelChange, error) {
	key, err := paths.AgentKeyIn(q, agent)
	if err != nil {
		return nil, err
	}
	_, id, ok := actor.Parse(key)
	if !ok {
		return nil, fmt.Errorf("agent has no roster row")
	}
	ids := []int64{id}
	parent, err := paths.SeatOf(q, key)
	if err != nil {
		return nil, err
	}
	if parent != "" {
		_, parentID, ok := actor.Parse(parent)
		if !ok {
			return nil, fmt.Errorf("agent seat has no parent row")
		}
		ids = append(ids, parentID)
	}
	before := make([][len(modelColumns)]*string, len(ids))
	for i, id := range ids {
		if before[i], err = readModelValues(q, id); err != nil {
			return nil, err
		}
	}
	if err := write(); err != nil {
		return nil, err
	}
	var changes []sessionstate.EndModelChange
	for i, id := range ids {
		after, err := readModelValues(q, id)
		if err != nil {
			return nil, err
		}
		for column, was := range before[i] {
			if now := after[column]; (was == nil) != (now == nil) || was != nil && *was != *now {
				changes = append(changes, sessionstate.EndModelChange{ID: id, Column: modelColumns[column], Was: was, Now: now})
			}
		}
	}
	return changes, nil
}
