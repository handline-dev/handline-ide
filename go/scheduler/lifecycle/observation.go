package lifecycle

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// observed runs a correction only while the terminal and hook evidence still
// match the observation. The check and correction share a write transaction.
func observed(q db.Q, agent, terminal string, mark int64, apply func(db.Q) error) (changed bool, err error) {
	work := func(tx db.Q) error {
		row, err := db.GetAgentState(tx, agent)
		if err != nil || row == nil || row.Terminal.String != terminal {
			return err
		}
		heard, err := db.HookAfter(tx, agent, mark)
		if err != nil || heard {
			return err
		}
		if err := apply(tx); err != nil {
			return err
		}
		changed = true
		return nil
	}
	database, ok := q.(*sql.DB)
	if !ok {
		err = work(q)
		return
	}
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = work(tx); err != nil {
		return false, err
	}
	err = tx.Commit()
	return changed, err
}
