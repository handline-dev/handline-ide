// Package workrefs is the record of the copy of a task's commits on the main computer: one row per claim.
package workrefs

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// A task's commits are copied to the main computer and kept there under one local ref per claim (task_refs); the ref is never pushed.
// The row is the record of that copy: the sha the main computer holds and when it took it, the workspace folder whose repository holds
// it, and what the machine the claim runs on last said it has (reported_*), which is what the main computer pulls next.

// Prefix is where the local refs of claims live in a repository.
const Prefix = "refs/handline/work/"

// EditsPrefix is private to a moved task's destination and is not mirrored with claim refs.
const EditsPrefix = "refs/handline/edits/"

// FinishRef holds an exact named-branch commit while its task is open.
func FinishRef(task, claim int64) string {
	return fmt.Sprintf("refs/handline/finish/%d-%d", task, claim)
}

// EditsRef names the snapshot made for one claim.
func EditsRef(task, claim int64) string { return fmt.Sprintf("%s%d-%d", EditsPrefix, task, claim) }

// ParseEditsRef accepts only the canonical ref for a task and claim.
func ParseEditsRef(ref string) (task, claim int64, ok bool) {
	name, found := strings.CutPrefix(ref, EditsPrefix)
	if !found {
		return 0, 0, false
	}
	taskText, claimText, found := strings.Cut(name, "-")
	if !found {
		return 0, 0, false
	}
	task, taskErr := strconv.ParseInt(taskText, 10, 64)
	claim, claimErr := strconv.ParseInt(claimText, 10, 64)
	return task, claim, taskErr == nil && claimErr == nil && task > 0 && claim >= 0 && EditsRef(task, claim) == ref
}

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

// Pin is the commit a task that moved starts at: where the claim before the current one left off, the claim ref that holds it, and the
// workspace folder whose repository it is in on the main computer.
type Pin struct {
	Task, Claim     int64  // the task and its current claim, which owes the start
	Ref, SHA        string // the claim ref that holds SHA, which the claim it was copied under named
	Keep            string // the current claim's own ref, which the start points at SHA
	Folder          string
	Edits, EditsRef string // snapshot and its private ref on the same closed claim, when present
}

// PinOwed is the pin the task's current claim has not started at yet, when a claim before it left a sha.
// Call in a transaction when the task's claim can change
// concurrently. sql.ErrNoRows: the task is closed.
func PinOwed(q db.Q, task int64) (pin Pin, ok bool, err error) {
	claim, keep, sha, folder, err := Current(q, task)
	if err != nil || sha == "" {
		return Pin{}, false, err
	}
	var started sql.NullInt64
	var ref, edits string
	var previousClaim int64
	if err = q.QueryRow("SELECT c.started_at, COALESCE(p.ref, ''), COALESCE(p.edits, ''), COALESCE(p.claim, 0) FROM task_refs c LEFT JOIN task_refs p ON p.task = c.task AND p.claim = "+
		"(SELECT MAX(claim) FROM task_refs WHERE task = c.task AND claim < c.claim AND closed_at IS NOT NULL AND sha != '') "+
		"WHERE c.task = ? AND c.claim = ?", task, claim).Scan(&started, &ref, &edits, &previousClaim); err != nil {
		return Pin{}, false, err
	}
	if started.Valid {
		return Pin{}, false, nil
	}
	pin = Pin{Task: task, Claim: claim, Ref: ref, SHA: sha, Keep: keep, Folder: folder, Edits: edits}
	if edits != "" {
		pin.EditsRef = EditsRef(task, previousClaim)
	}
	return pin, true, nil
}

// NoteEdits records a snapshot on the closed claim as part of the move's transaction.
func NoteEdits(q db.Q, task, claim int64, sha string) error {
	result, err := q.Exec("UPDATE task_refs SET edits = ? WHERE task = ? AND claim = ? AND closed_at IS NOT NULL AND sha != ''", sha, task, claim)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return fmt.Errorf("cannot keep edits without their closed claim")
	}
	return err
}

// NeedsStart reports whether a moved claim has yet to take its own worktree.
func NeedsStart(q db.Q, task int64) (bool, error) {
	var claim int64
	var started sql.NullInt64
	err := q.QueryRow("SELECT t.claim, r.started_at FROM tasks t LEFT JOIN task_refs r ON r.task = t.id AND r.claim = t.claim WHERE t.id = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL", task).Scan(&claim, &started)
	if err != nil {
		return false, err
	}
	return claim > 0 && !started.Valid, nil
}

// Begun is whether this holder has the task and its current claim has started.
func Begun(q db.Q, agent string, task int64) (bool, error) {
	needed, err := NeedsStart(q, task)
	if err != nil || needed {
		return false, err
	}
	return db.InHand(q, agent, task)
}

// Start records the current claim once its worktree has been taken.
func Start(q db.Q, task, claim int64, agent string, at int64) error {
	_, err := q.Exec("INSERT INTO task_refs(task, claim, ref, started_at) SELECT id, claim, ? || id || '-' || claim, ? FROM tasks WHERE id = ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL AND EXISTS (SELECT 1 FROM agent_state WHERE agent = ? AND current_task = tasks.id) ON CONFLICT(task, claim) DO UPDATE SET started_at = COALESCE(task_refs.started_at, excluded.started_at) WHERE task_refs.closed_at IS NULL", Prefix, at, task, claim, agent)
	return err
}

// StartPinned records the claim's start and the pin it started at in one write.
// If the task is no longer eligible, the next session still starts at its pin.
func StartPinned(q db.Q, pin Pin, at int64, node, agent, folder string) error {
	_, err := q.Exec("UPDATE task_refs SET started_at = ?, sha = CASE WHEN ? = '' THEN ? ELSE sha END, folder = CASE WHEN ? = '' THEN ? ELSE folder END, copied_at = CASE WHEN ? = '' THEN ? ELSE copied_at END, removed_at = CASE WHEN ? = '' THEN NULL ELSE removed_at END "+
		"WHERE task = ? AND claim = ? AND closed_at IS NULL AND started_at IS NULL AND EXISTS (SELECT 1 FROM tasks t JOIN agent_state a ON a.current_task = t.id WHERE t.id = ? AND t.claim = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL AND a.agent = ?)",
		at, node, pin.SHA, node, folder, node, at, node, pin.Task, pin.Claim, pin.Task, pin.Claim, agent)
	return err
}

// Unstarted reports whether this claim has no recorded start.
func Unstarted(q db.Q, task, claim int64) (bool, error) {
	var started sql.NullInt64
	err := q.QueryRow("SELECT r.started_at FROM tasks t LEFT JOIN task_refs r ON r.task = t.id AND r.claim = t.claim WHERE t.id = ? AND t.claim = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL", task, claim).Scan(&started)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return !started.Valid, err
}

// Unstart withdraws a start made by a wake that placement held before opening a terminal.
func Unstart(q db.Q, task, claim, at int64) error {
	_, err := q.Exec("UPDATE task_refs SET started_at = NULL WHERE task = ? AND claim = ? AND started_at = ? AND closed_at IS NULL", task, claim, at)
	return err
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

// NoteFinishFolder records where a finish ref will be written without changing the claim's HEAD copy.
func NoteFinishFolder(q db.Q, task, claim int64, folder string) (bool, error) {
	result, err := q.Exec("UPDATE task_refs SET folder = CASE WHEN sha = '' THEN ? ELSE folder END, removed_at = NULL WHERE task = ? AND claim = ? AND closed_at IS NULL "+
		"AND EXISTS (SELECT 1 FROM tasks WHERE id = ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL)", folder, task, claim, task, claim)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// NoteLocal records a local commit and forgets a report from the previous device.
func NoteLocal(q db.Q, task, claim int64, sha, folder string, at int64) error {
	_, err := q.Exec("UPDATE task_refs SET sha = ?, folder = ?, copied_at = ?, removed_at = NULL, reported_sha = '' WHERE task = ? AND claim = ? AND closed_at IS NULL "+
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
	CopiedAt                                              int64
	Ref, SHA, Folder, Edits                               string // what the main computer holds, and its repository's workspace folder
	ReportedSHA, ReportedNode, ReportedAgent, ReportedDir string // what the claim's machine said it has, for which agent, and its folder as that machine names it
}

// ForFinish reads the current claim and its device for a finish: the machine its holder's open session reports, else the one the task keeps.
func ForFinish(q db.Q, task int64) (node string, work Row, err error) {
	err = q.QueryRow(`SELECT COALESCE((SELECT NULLIF(s.node, '') FROM agent_state s WHERE s.agent = COALESCE((SELECT agent FROM task_turns WHERE task_id = t.id ORDER BY pos DESC LIMIT 1), t.owner) AND s.current_task = t.id AND COALESCE(s.terminal, '') <> '' AND COALESCE(s.closed_at, 0) = 0), t.device, ''), COALESCE(r.ref, ''), COALESCE(r.sha, ''), COALESCE(r.folder, '') FROM tasks t LEFT JOIN task_refs r ON r.task = t.id AND r.claim = t.claim WHERE t.id = ?`, task).Scan(&node, &work.Ref, &work.SHA, &work.Folder)
	return
}

const workRefColumns = "SELECT r.task, r.claim, r.ref, r.sha, r.folder, r.reported_sha, r.reported_node, r.reported_agent, r.reported_folder, COALESCE(r.copied_at, 0), r.edits FROM task_refs r JOIN tasks t ON t.id = r.task "

// CurrentRow reads the current claim's copy and report after Current has created its row.
func CurrentRow(q db.Q, task int64) (Row, error) {
	rows, err := workRefRows(q, workRefColumns+"WHERE r.task = ? AND r.claim = t.claim", task)
	if err != nil {
		return Row{}, err
	}
	if len(rows) == 0 {
		return Row{}, sql.ErrNoRows
	}
	return rows[0], nil
}

// Previous reads the most recent closed claim whose copy is held here.
func Previous(q db.Q, task, claim int64) (Row, error) {
	const heldHere = true
	return previous(q, task, claim, heldHere)
}

// PreviousPin is the latest closed claim with a pin, even when its copied folder is unavailable.
func PreviousPin(q db.Q, task, claim int64) (Row, error) {
	const includeMissingFolder = false
	return previous(q, task, claim, includeMissingFolder)
}

func previous(q db.Q, task, claim int64, heldHere bool) (Row, error) {
	var folder sqltext.SQL
	if heldHere {
		folder = " AND r.folder != ''"
	}
	rows, err := workRefRows(q, workRefColumns+"WHERE r.task = ? AND r.claim < ? AND r.closed_at IS NOT NULL AND r.sha != ''"+folder+" ORDER BY r.claim DESC LIMIT 1", task, claim)
	if err != nil {
		return Row{}, err
	}
	if len(rows) == 0 {
		return Row{}, nil
	}
	return rows[0], nil
}

func workRefRows(q db.Q, query sqltext.SQL, args ...any) ([]Row, error) {
	return db.Collect[Row](q.Query(string(query), args...))(func(rows *sql.Rows) (Row, error) {
		var w Row
		err := rows.Scan(&w.Task, &w.Claim, &w.Ref, &w.SHA, &w.Folder, &w.ReportedSHA, &w.ReportedNode, &w.ReportedAgent, &w.ReportedDir, &w.CopiedAt, &w.Edits)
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
	return workRefRows(q, workRefColumns+"WHERE r.removed_at IS NULL AND (r.sha != '' OR r.reported_sha != '' OR r.folder != '') AND (t.done_evidence IS NOT NULL OR t.discarded_by IS NOT NULL) ORDER BY r.task, r.claim")
}

// ForgetClosed forgets what the task's claims hold here, only while it remains closed, and reports whether their refs may now be
// removed. All claims in one write: a task reopened meanwhile either keeps all its pins or owes none.
func ForgetClosed(q db.Q, task int64) (bool, error) {
	result, err := q.Exec("UPDATE task_refs SET sha = '', edits = '' WHERE task = ? AND removed_at IS NULL AND EXISTS (SELECT 1 FROM tasks WHERE id = ? AND (done_evidence IS NOT NULL OR discarded_by IS NOT NULL))", task, task)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

// MarkRemoved records that the refs of a forgotten claim are gone, so a reopened task starts its copy again. A task reopened since the
// forget keeps what its device reported, which is pulled again. folder is where the refs were removed: a claim that moved since is
// left for the next pass.
func MarkRemoved(q db.Q, task, claim int64, folder string, at int64) error {
	_, err := q.Exec("UPDATE task_refs SET reported_sha = '', removed_at = ? WHERE task = ? AND claim = ? AND sha = '' AND folder = ? AND EXISTS (SELECT 1 FROM tasks WHERE id = ? AND (done_evidence IS NOT NULL OR discarded_by IS NOT NULL))", at, task, claim, folder, task)
	return err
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

// MoveFolder records the preserved location only if the old location still holds the claim.
func MoveFolder(q db.Q, task, claim int64, from, to string) error {
	_, err := q.Exec("UPDATE task_refs SET folder = ? WHERE task = ? AND claim = ? AND folder = ?", to, task, claim, from)
	return err
}

// Release lets go of the machine task is kept on, from, without a move: it closes the current claim at what the main computer holds,
// nothing when it holds no copy, so the next claim starts there, wherever it is placed. Nothing when the task is not kept on from.
func Release(q db.Q, task int64, from string, at int64) error {
	b, ok := q.(interface{ Begin() (*sql.Tx, error) })
	if !ok {
		return release(q, task, from, at)
	}
	tx, err := b.Begin()
	if err != nil {
		return err
	}
	if err := release(tx, task, from, at); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func release(q db.Q, task int64, from string, at int64) error {
	if db.TaskDevice(q, task) != from {
		return nil
	}
	if _, _, _, _, err := Current(q, task); err != nil {
		return err
	}
	row, err := CurrentRow(q, task)
	if err != nil {
		return err
	}
	if row.Folder == "" {
		row.SHA = ""
	}
	if err := Close(q, task, row.Claim, row.SHA, at); err != nil {
		return err
	}
	return db.ClearTaskDevice(q, task, from)
}
