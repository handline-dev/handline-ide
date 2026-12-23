package rulesfold

import (
	"context"
	"database/sql"
	"time"

	"github.com/handline/handline/go/data/db"
)

// Step folds person's next batch of words into their rules and the lessons of the agents whose work they corrected: it reads past the
// cursors, asks model, validates the answer and, when write, writes the rules and lessons and moves the cursors in one transaction. A
// batch of only acks moves the cursors and asks nothing unless the rules need scope. When the rules, roster or cursors changed while the model answered (a Redo
// added a lesson), nothing is written: the next step reads the batch again. An agent lesson that does not validate, or no longer can be
// written (past the agent's cap, or merging a lesson gone meanwhile), is left out and the rest written.
func Step(ctx context.Context, d *sql.DB, person string, model Model, write bool) (Result, error) {
	return step(ctx, d, person, model, passOptions{write: write, ownerBatch: true, reviewOwner: true, now: time.Now()})
}

// Due is whether a backlog waits or new words or changed scope are ready for the daily fold.
// A fold that failed waits a day from its try.
func Due(q db.Q, person string, now time.Time) (bool, error) {
	const canReview = true
	_, due, err := duePass(q, person, now, canReview)
	return due, err
}
