package handoff

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// Keep writes the record and clears only the ask that supplied its note. The caller supplies its transaction.
func Keep(q db.Q, agent, text string, ask int64) error {
	if err := db.SetHandoff(q, agent, text); err != nil {
		return err
	}
	return clearAsk(q, agent, ask)
}

func clearAsk(q db.Q, agent string, ask int64) error {
	if ask == 0 {
		return nil
	}
	cleared, err := db.ClearCursorAt(q, noteKey(agent), ask)
	if err != nil || !cleared {
		return err
	}
	return db.SetMeta(q, noteKindKey(agent), "")
}

func (e *Env) askTransaction(work func(db.Q) error) error {
	database, ok := e.DB.(*sql.DB)
	if !ok {
		return work(e.DB)
	}
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (e *Env) newAsk(agent, kind string) (int64, error) {
	var ask int64
	err := e.askTransaction(func(q db.Q) error {
		var err error
		ask, err = db.AddEvent(q, agent, "handoff_asked", db.KV{K: "kind", V: kind})
		if err != nil {
			return err
		}
		if err := db.SetCursor(q, noteKey(agent), ask); err != nil {
			return err
		}
		return db.SetMeta(q, noteKindKey(agent), kind)
	})
	return ask, err
}

func (e *Env) clearFailedAsk(agent string, ask int64) error {
	return e.askTransaction(func(q db.Q) error {
		if err := clearAsk(q, agent, ask); err != nil {
			return err
		}
		return db.DeleteEvent(q, ask)
	})
}

func (e *Env) keepRecord(agent, text string, ask int64) error {
	database, ok := e.DB.(*sql.DB)
	if !ok {
		return Keep(e.DB, agent, text, ask)
	}
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := Keep(tx, agent, text, ask); err != nil {
		return err
	}
	return tx.Commit()
}
