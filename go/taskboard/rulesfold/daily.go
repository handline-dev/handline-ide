package rulesfold

import (
	"context"
	"database/sql"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/kit/actor"
)

const (
	// Every is how long a person's rules wait between two folds, unless a backlog waits.
	Every = 24 * time.Hour
	// LookEvery is how often the daemon looks whether a fold is due.
	LookEvery = time.Hour
)

// Daily folds each person's new words into their rules once a day, and a backlog (the first fold over all history, or one a stopped
// daemon left) a batch after another until it is read. It is a level trigger: it looks at the cursors, never at what happened since.
type Daily struct {
	DB *sql.DB
	// Model is the model to ask now for person's fold, on an account of theirs; false when none of theirs may be spent.
	Model func(person string) (Model, bool)
	Log   func(format string, args ...any)
	Now   func() time.Time
	// Dream compacts the person's agents' memories after their rules fold.
	Dream func(context.Context, string)
	// Publish presents committed review plans through the regular proposal store.
	Publish func() error
	// CanReview is whether the person may decide their own preferences with proposal.decide.
	CanReview func(person string) bool

	running  atomic.Bool
	lastLook time.Time
}

// Check looks, at most once in LookEvery, whether a person's fold is due, and runs the due ones in the background; it never waits on a
// model. ctx ends a fold in flight.
func (d *Daily) Check(ctx context.Context) {
	now := d.Now()
	if now.Sub(d.lastLook) < LookEvery || !d.running.CompareAndSwap(false, true) {
		return
	}
	d.lastLook = now
	go func() {
		defer d.running.Store(false)
		d.publish()
		people, err := People(d.DB)
		if err != nil {
			d.Log("rules fold: %v", err)
			return
		}
		for _, p := range people {
			d.run(ctx, p)
			if d.Dream != nil && ctx.Err() == nil {
				d.Dream(ctx, p)
			}
		}
	}()
}

// run steps person's fold when it is due, and on while each step leaves more to read.
func (d *Daily) run(ctx context.Context, person string) {
	canReview := d.CanReview == nil || d.CanReview(person)
	ownerBatch, due, err := duePass(d.DB, person, d.Now(), canReview)
	if err != nil || !due {
		if err != nil {
			d.Log("rules fold %s: %v", person, err)
		}
		return
	}
	for ctx.Err() == nil {
		model, ok := d.Model(person)
		if !ok {
			return
		}
		options := passOptions{write: true, ownerBatch: ownerBatch, reviewOwner: canReview, now: d.Now()}
		res, err := step(ctx, d.DB, person, model, options)
		if err != nil {
			d.Log("rules fold %s: %v", person, err)
			if err := tried(d.DB, person, d.Now()); err != nil {
				d.Log("rules fold %s: %v", person, err)
			}
			return
		}
		d.publish()
		d.Log("rules fold %s: %d items read, %d rules, %d proposed changes, %d agent lessons, %d skipped", person, res.Items,
			len(res.Rules), len(res.Review), len(res.Lessons), len(res.Skipped))
		if !res.More {
			return
		}
	}
}

func (d *Daily) publish() {
	if d.Publish != nil {
		if err := d.Publish(); err != nil {
			d.Log("rules fold publication: %v", err)
		}
	}
}

// People are the keys of the people who may write comments.
func People(q db.Q) ([]string, error) {
	return db.Collect[string](q.Query("SELECT id FROM people WHERE removed_at IS NULL ORDER BY id"))(func(rows *sql.Rows) (string, error) {
		var id int64
		err := rows.Scan(&id)
		return actor.Key(actor.Person, id), err
	})
}

// Due is whether a backlog waits or new words or changed scope are ready for the daily fold.
// A fold that failed waits a day from its try.
func Due(q db.Q, person string, now time.Time) (bool, error) {
	const canReview = true
	_, due, err := duePass(q, person, now, canReview)
	return due, err
}

func duePass(q db.Q, person string, now time.Time, canReview bool) (owner, due bool, err error) {
	cur, err := ReadCursors(q, person)
	if err != nil {
		return false, false, err
	}
	b, err := ReadBatch(q, person, cur, Budget)
	if err != nil {
		return false, false, err
	}
	agents, err := ruleAgents(q, person)
	if err != nil {
		return false, false, err
	}
	rescope, err := lessons.RulesNeedScope(q, person, agents)
	if err != nil {
		return false, false, err
	}
	compact, err := agentCompactions(q, agents, now)
	if err != nil {
		return false, false, err
	}
	hasOwnerWork := rescope || b.Next != cur
	if canReview && !hasOwnerWork {
		hasOwnerWork, err = firstCanonReview(q, person, agents)
	}
	if err != nil || (!hasOwnerWork && len(compact) == 0) {
		return false, false, err
	}
	var written, failed int64
	if err := q.QueryRow("SELECT COALESCE(MAX(CASE WHEN name != ? THEN updated END), 0), COALESCE(MAX(CASE WHEN name = ? THEN updated END), 0) "+
		"FROM cursors WHERE name IN (?, ?, ?)", cursorName(person, sourceTried), cursorName(person, sourceTried),
		cursorName(person, sourceComments), cursorName(person, sourceChat), cursorName(person, sourceTried)).Scan(&written, &failed); err != nil {
		return false, false, err
	}
	if failed > written && now.Sub(time.Unix(failed, 0)) < Every {
		return false, false, nil
	}
	owner = hasOwnerWork && (b.Full || now.Sub(time.Unix(written, 0)) >= Every)
	return owner, owner || len(compact) > 0, nil
}

// tried records a fold of person's that failed at now.
func tried(q db.Q, person string, now time.Time) error {
	return db.TouchCursor(q, cursorName(person, sourceTried), now.Unix())
}
