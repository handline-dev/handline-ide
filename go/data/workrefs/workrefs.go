// Package workrefs is the record of the copy of a task's commits on the main computer: one row per claim.
package workrefs

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// A task's commits are copied to the main computer and kept there under one local ref per claim (task_refs); the ref is never pushed.
// The row is the record of that copy: the sha the main computer holds and when it took it, the workspace folder whose repository holds
// it, and what the machine the claim runs on last said it has (reported_*), which is what the main computer pulls next.

// Prefix is where the local refs of claims live in a repository.
const Prefix = "refs/handline/work/"

// Current returns the current claim's local ref and the latest sha and original workspace folder a claim before it left off at.
// Call in a transaction when the task's claim can change concurrently. sql.ErrNoRows: the task is closed.
func Current(q db.Q, task int64) (claim int64, ref, fromSHA, fromFolder string, err error) {
	_, err = q.Exec("INSERT INTO task_refs(task, claim, ref) SELECT id, claim, ? || id || '-' || claim FROM tasks WHERE id = ? AND done_evidence IS NULL AND discarded_by IS NULL ON CONFLICT(task, claim) DO NOTHING", Prefix, task)
	if err != nil {
		return
	}
	err = q.QueryRow("SELECT t.claim, r.ref, COALESCE(p.sha, ''), COALESCE(p.folder, '') FROM tasks t JOIN task_refs r ON r.task = t.id AND r.claim = t.claim "+
		"LEFT JOIN task_refs p ON p.task = t.id AND p.claim = (SELECT MAX(claim) FROM task_refs WHERE task = t.id AND claim < t.claim AND closed_at IS NOT NULL AND sha != '') "+
		"WHERE t.id = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL", task).Scan(&claim, &ref, &fromSHA, &fromFolder)
	return
}

// NoteReported keeps what the machine node says the current claim's work is at: the sha, and the folder of its repository as that
// machine has it. A report of a claim that moved or closed is ignored.
func NoteReported(q db.Q, task, claim int64, node, agent, folder, sha string) error {
	_, err := q.Exec("UPDATE task_refs SET reported_sha = ?, reported_node = ?, reported_agent = ?, reported_folder = ? WHERE task = ? AND claim = ? AND closed_at IS NULL "+
		"AND EXISTS (SELECT 1 FROM tasks WHERE id = ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL)", sha, node, agent, folder, task, claim, task, claim)
	return err
}

// NoteCopied records that the main computer holds sha under the claim's ref, in the repository of the workspace's own folder. Only
// the current, open claim takes it, so a late copy cannot change a pin.
func NoteCopied(q db.Q, task, claim int64, sha, folder string, at int64) error {
	_, err := q.Exec("UPDATE task_refs SET sha = ?, folder = ?, copied_at = ?, removed_at = NULL WHERE task = ? AND claim = ? AND closed_at IS NULL "+
		"AND EXISTS (SELECT 1 FROM tasks WHERE id = ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL)", sha, folder, at, task, claim, task, claim)
	return err
}

// Close pins the sha the main computer holds as the claim is moved. It belongs in the move transaction.
func Close(q db.Q, task, claim int64, sha string, at int64) error {
	result, err := q.Exec("UPDATE task_refs SET sha = ?, closed_at = ? WHERE task = ? AND claim = ? AND closed_at IS NULL AND (? = '' OR folder != '')", sha, at, task, claim, sha)
	if err != nil || sha == "" {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return fmt.Errorf("cannot pin a SHA without its open claim")
	}
	return err
}

// Row is one claim's copy record.
type Row struct {
	Task, Claim                                           int64
	Ref, SHA, Folder                                      string // what the main computer holds, and its repository's workspace folder
	ReportedSHA, ReportedNode, ReportedAgent, ReportedDir string // what the claim's machine said it has, for which agent, and its folder as that machine names it
}

// ForFinish reads the current claim and its device for a finish.
func ForFinish(q db.Q, task int64) (node string, work Row, err error) {
	err = q.QueryRow(`SELECT COALESCE(t.device, ''), COALESCE(r.ref, ''), COALESCE(r.sha, ''), COALESCE(r.folder, '') FROM tasks t LEFT JOIN task_refs r ON r.task = t.id AND r.claim = t.claim WHERE t.id = ?`, task).Scan(&node, &work.Ref, &work.SHA, &work.Folder)
	return
}

const workRefColumns = "SELECT r.task, r.claim, r.ref, r.sha, r.folder, r.reported_sha, r.reported_node, r.reported_agent, r.reported_folder FROM task_refs r JOIN tasks t ON t.id = r.task "

func workRefRows(q db.Q, query sqltext.SQL, args ...any) ([]Row, error) {
	return db.Collect[Row](q.Query(string(query), args...))(func(rows *sql.Rows) (Row, error) {
		var w Row
		err := rows.Scan(&w.Task, &w.Claim, &w.Ref, &w.SHA, &w.Folder, &w.ReportedSHA, &w.ReportedNode, &w.ReportedAgent, &w.ReportedDir)
		return w, err
	})
}

// Pending are the open claims whose machine reported work the main computer does not hold yet (a sha recorded before the copy record has no folder, so it counts as not held), oldest task first.
func Pending(q db.Q) ([]Row, error) {
	return workRefRows(q, workRefColumns+"WHERE r.closed_at IS NULL AND r.claim = t.claim AND t.done_evidence IS NULL AND t.discarded_by IS NULL "+
		"AND r.reported_sha != '' AND (r.reported_sha != r.sha OR r.folder = '') ORDER BY r.task")
}

// Held are the refs the main computer keeps for open tasks: every claim of them that holds a sha in a repository here, so a mirror holds what a move
// may still need.
func Held(q db.Q) ([]Row, error) {
	return workRefRows(q, workRefColumns+"WHERE r.sha != '' AND r.folder != '' AND r.removed_at IS NULL AND t.done_evidence IS NULL AND t.discarded_by IS NULL ORDER BY r.task, r.claim")
}

// Closed are the claims of closed tasks whose ref has not been removed yet: it goes with the task.
func Closed(q db.Q) ([]Row, error) {
	return workRefRows(q, workRefColumns+"WHERE r.removed_at IS NULL AND (r.sha != '' OR r.reported_sha != '') AND (t.done_evidence IS NOT NULL OR t.discarded_by IS NOT NULL) ORDER BY r.task, r.claim")
}

// MarkRemoved records that the claim's ref is gone: what it held is forgotten, so a reopened task starts its copy again.
func MarkRemoved(q db.Q, task, claim, at int64) error {
	_, err := q.Exec("UPDATE task_refs SET sha = '', reported_sha = '', removed_at = ? WHERE task = ? AND claim = ?", at, task, claim)
	return err
}

// ClaimReportedBy is the task and claim whose work node last reported for agent (task_refs's reported_*), the newest row if several;
// found is false when it reported none.
func ClaimReportedBy(q db.Q, node, agent string) (task, claim int64, found bool, err error) {
	err = q.QueryRow("SELECT task, claim FROM task_refs WHERE reported_node = ? AND reported_agent = ? AND reported_sha != '' ORDER BY rowid DESC LIMIT 1", node, agent).Scan(&task, &claim)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	return task, claim, err == nil, err
}

// RescueRow is the copy record of claim of task, whatever its state: made when the claim has none, so a rescue of work the machine never
// reported has a ref to be copied to.
func RescueRow(q db.Q, task, claim int64) (Row, error) {
	if _, err := q.Exec("INSERT INTO task_refs(task, claim, ref) VALUES(?, ?, ? || ? || '-' || ?) ON CONFLICT(task, claim) DO NOTHING", task, claim, Prefix, task, claim); err != nil {
		return Row{}, err
	}
	w := Row{Task: task, Claim: claim}
	err := q.QueryRow("SELECT ref, sha, folder FROM task_refs WHERE task = ? AND claim = ?", task, claim).Scan(&w.Ref, &w.SHA, &w.Folder)
	return w, err
}

// NoteRescued records that the main computer holds sha, a rescue of the work of claim of task, under the claim's ref in folder's repository:
// unlike NoteCopied the claim may have moved or closed, since a rescue is made when its session is taken back.
func NoteRescued(q db.Q, task, claim int64, sha, folder string, at int64) error {
	_, err := q.Exec("UPDATE task_refs SET sha = ?, folder = ?, copied_at = ?, removed_at = NULL WHERE task = ? AND claim = ?", sha, folder, at, task, claim)
	return err
}
