// Package sessionstate is the one writer of an agent's session state: agent_state's state, terminal, closed mark, resume id, wake time,
// detail, park reason and stop record. Every other package tells it what happened; data/db only reads those columns, and inserts a
// row's first IDLE (db.EnsureAgentState).
package sessionstate

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
	"github.com/handline/handline/go/kit/store"
)

// write puts the agent in state. Whatever the old state left behind goes with it: a wake time, park reason or detail not given is
// cleared.
func write(q db.Q, agent, state string, wakeAt int64, reason, detail string) error {
	_, err := q.Exec("INSERT INTO agent_state(agent, state, wake_at, detail, updated, park_reason) VALUES(?,?,?,?,?,?) ON CONFLICT(agent) DO UPDATE SET state=excluded.state, wake_at=excluded.wake_at, detail=excluded.detail, updated=excluded.updated, park_reason=excluded.park_reason",
		agent, state, nullInt(wakeAt), db.NullStr(detail), db.Now(), db.NullStr(reason))
	if err == nil && state == rowstate.Stalled {
		err = stallSeen(q, agent)
	}
	return err
}

func idle(q db.Q, agent, detail string) error { return write(q, agent, rowstate.Idle, 0, "", detail) }

func change(q db.Q, agent string, e event, wakeAt int64, reason, detail string) error {
	return atomically(q, func(q db.Q) error {
		row, err := db.GetAgentState(q, agent)
		if err != nil {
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
		return write(q, agent, result.state, wakeAt, reason, detail)
	})
}

// atomically runs f in one transaction: q's own when it is one, else a new one.
func atomically(q db.Q, f func(db.Q) error) error {
	database, ok := q.(*sql.DB)
	if !ok {
		return f(q)
	}
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func nullInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

// stallSeen moves agent's db.UnstallCursor to the newest request, as it stalls.
func stallSeen(q db.Q, agent string) error {
	newest, err := store.NewestRequest(q)
	if err != nil {
		return err
	}
	return db.SetCursor(q, db.UnstallCursor(agent), newest)
}
