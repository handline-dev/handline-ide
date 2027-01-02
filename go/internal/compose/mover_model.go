package compose

import (
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
)

var modelColumns = [...]string{"model", "vendor", "effort", "account"}

func readModelValues(q db.Q, id int64) (values [len(modelColumns)]*string, err error) {
	for i, column := range modelColumns {
		if values[i], err = sessionstate.ModelValue(q, sessionstate.EndModelChange{ID: id, Column: column}); err != nil {
			return values, err
		}
	}
	return values, nil
}

func applyEndModel(q db.Q, home, agent, model, by string) ([]sessionstate.EndModelChange, string, error) {
	key, err := paths.AgentKeyIn(q, agent)
	if err != nil {
		return nil, "", err
	}
	_, id, ok := actor.Parse(key)
	if !ok {
		return nil, "", fmt.Errorf("agent has no roster row")
	}
	ids := []int64{id}
	parent, err := paths.SeatOf(q, key)
	if err != nil {
		return nil, "", err
	}
	if parent != "" {
		_, parentID, ok := actor.Parse(parent)
		if !ok {
			return nil, "", fmt.Errorf("agent seat has no parent row")
		}
		ids = append(ids, parentID)
	}
	before := make([][len(modelColumns)]*string, len(ids))
	for i, id := range ids {
		before[i], err = readModelValues(q, id)
		if err != nil {
			return nil, "", err
		}
	}
	why, err := settingsreg.WriteField(team.NewRosterOn(q, home), q, agent, agent, "model", model, by, time.Now().Unix())
	if err != nil || why != "" {
		return nil, why, err
	}
	var changes []sessionstate.EndModelChange
	for i, id := range ids {
		after, err := readModelValues(q, id)
		if err != nil {
			return nil, "", err
		}
		for column, was := range before[i] {
			if now := after[column]; (was == nil) != (now == nil) || was != nil && *was != *now {
				changes = append(changes, sessionstate.EndModelChange{ID: id, Column: modelColumns[column], Was: was, Now: now})
			}
		}
	}
	return changes, "", nil
}
