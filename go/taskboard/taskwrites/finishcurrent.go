package taskwrites

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
)

// startCurrentForFinish records the holder's own finish attempt as taking its current task. This must commit before a copy-wait
// refusal, so the runner's next report can be associated with the task.
func startCurrentForFinish(database *sql.DB, agent string, tid int64, node string) (bool, error) {
	inHand, err := db.InHand(database, agent, tid)
	if err != nil || inHand {
		return false, err
	}
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	task, err := getTask(tx, tid)
	if err != nil || task == nil || task.Acting != agent || task.done() || task.DiscardedBy.Valid && task.DiscardedBy.String != "" {
		return false, err
	}
	current, held, err := db.CurrentTask(tx, agent)
	if err != nil || !held || current != tid {
		return false, err
	}
	needsStart, err := workrefs.NeedsStart(tx, tid)
	if err != nil || needsStart {
		return false, err
	}
	inHand, err = db.InHand(tx, agent, tid)
	if err != nil || inHand {
		return false, err
	}
	kept, _, err := workrefs.ForFinish(tx, tid)
	if err != nil || kept != "" && kept != node {
		return false, err
	}
	if err := addEvent(tx, agent, "task_start", kv{"task_id", tid}, kv{"was_current", tid}); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
