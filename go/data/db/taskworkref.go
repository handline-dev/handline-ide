package db

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// WorkRef returns the current claim's private ref and the latest SHA pinned by a previous claim.
// Call in a transaction when the task's claim can change concurrently.
func WorkRef(q Q, task int64) (claim int64, ref, fromSHA string, err error) {
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		return
	}
	ref = "refs/handline/" + hex.EncodeToString(random[:])
	_, err = q.Exec("INSERT INTO task_refs(task, claim, ref) SELECT id, claim, ? FROM tasks WHERE id = ? AND done_evidence IS NULL AND discarded_by IS NULL ON CONFLICT(task, claim) DO NOTHING", ref, task)
	if err != nil {
		return
	}
	err = q.QueryRow("SELECT t.claim, r.ref, COALESCE((SELECT sha FROM task_refs WHERE task = t.id AND claim < t.claim AND closed_at IS NOT NULL AND sha != '' ORDER BY claim DESC LIMIT 1), '') FROM tasks t JOIN task_refs r ON r.task = t.id AND r.claim = t.claim WHERE t.id = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL", task).Scan(&claim, &ref, &fromSHA)
	return
}

// NoteWorkPushed records only the current, open claim; a late report cannot change a pinned SHA.
func NoteWorkPushed(q Q, task, claim int64, ref, sha string, at int64) error {
	_, err := q.Exec("UPDATE task_refs SET sha = ?, pushed_at = ? WHERE task = ? AND claim = ? AND ref = ? AND closed_at IS NULL AND EXISTS (SELECT 1 FROM tasks WHERE id = ? AND claim = ?)", sha, at, task, claim, ref, task, claim)
	return err
}

// CloseWorkRef pins the SHA observed on GitHub as the claim is moved. It belongs in the move transaction.
func CloseWorkRef(q Q, task, claim int64, sha string, at int64) error {
	result, err := q.Exec("UPDATE task_refs SET sha = ?, closed_at = ? WHERE task = ? AND claim = ? AND closed_at IS NULL", sha, at, task, claim)
	if err != nil || sha == "" {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return fmt.Errorf("cannot pin a SHA without its open claim")
	}
	return err
}
