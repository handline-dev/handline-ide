package taskwrites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
)

// PageGivenBack is a person's hold of agent's browser page that ended: each task whose top turn is a person's, put on with a comment that
// carries that page, goes back to the agent that asked, with line as the daemon's comment, never as the person's words. It answers the
// tasks given back.
func PageGivenBack(d *sql.DB, home string, tell Teller, agent, line string) ([]int64, error) {
	tids, err := db.PageTurns(d, agent, 0)
	if err != nil {
		return nil, err
	}
	var back []int64
	var errs []error
	for _, tid := range tids {
		popped, ok, err := pageBack(d, home, tell, tid, agent, line)
		if err != nil {
			errs = append(errs, fmt.Errorf("task %d: %w", tid, err))
			continue
		}
		if ok {
			popped.tell(tell)
			back = append(back, tid)
		}
	}
	return back, errors.Join(errs...)
}

// pageBack passes the person's turn on tid back to agent, which put it on with a comment carrying its page, the daemon's comment its note;
// ok false when the turn on top is no longer that one.
func pageBack(d *sql.DB, home string, tell Teller, tid int64, agent, line string) (Popped, bool, error) {
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return Popped{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if still, err := db.PageTurns(tx, agent, tid); err != nil || len(still) == 0 {
		return Popped{}, false, err
	}
	mid, err := db.AddComment(tx, tid, "daemon", line)
	if err != nil {
		return Popped{}, false, err
	}
	popped, err := popTurnTold(tx, home, tell, tid, agent, db.TurnPass, line, mid, fmt.Sprintf("T%d is your turn again: %s", tid, line))
	if err != nil {
		return Popped{}, false, err
	}
	if popped.Asked != nil && !popped.Asked.OK {
		return Popped{}, false, fmt.Errorf("the turn could not go back: %s", popped.Asked.Msg)
	}
	return popped, true, tx.Commit()
}
