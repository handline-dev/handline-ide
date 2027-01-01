package db

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/sqltext"
)

// A task's branches are every branch a finish recorded its change on (task_branches): they live while the task is open, and the daemon
// removes them once it is closed (housekeeping.TaskBranches).

// TaskBranch is one branch recorded for a task, with what its removal reads of the task.
type TaskBranch struct {
	Task              int64
	Repo, Branch, Tip string
	RemovedTip        string // the tip removed, "" while nothing was
	Owner             string // the task's assignee, whose person's GitHub origin's copy is removed as
	Done              bool   // done, not discarded: read of the task that carries it when it was merged into another
	ClosedAt          int64  // when it was done or discarded, as Done
}

// TaskBranchTip is the last live tip recorded for this task and branch.
func TaskBranchTip(q Q, task int64, repo, branch string) (string, error) {
	var tip string
	err := q.QueryRow("SELECT tip FROM task_branches WHERE task_id = ? AND repo = ? AND branch = ? AND removed_tip = ''", task, repo, branch).Scan(&tip)
	return tip, err
}

// recordTaskBranch keeps c's branch among its task's branches, its tip the one read now; a removal marked on it before is cleared, as
// the branch is there again.
func recordTaskBranch(q Q, c RecordedChange, at int64) error {
	if c.Branch == "" {
		return nil
	}
	_, err := q.Exec("INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(?, ?, ?, ?, ?) "+
		"ON CONFLICT(task_id, repo, branch) DO UPDATE SET tip = excluded.tip, at = excluded.at, removed_tip = '', removed_at = NULL",
		c.Task, c.Repo, c.Branch, c.Tip, at)
	return err
}

// carriers maps a task merged into another to the task that carries its work now: the first open one along its merges, else the last.
// The cap stops a loop of merges a reopen could leave.
const carriers = "WITH RECURSIVE chain(id, at, depth) AS (SELECT k.id, k.merged_into, 1 FROM tasks k WHERE k.merged_into IS NOT NULL AND NOT (" + taskOpenK + ") " +
	"UNION SELECT chain.id, k.merged_into, chain.depth + 1 FROM chain JOIN tasks k ON k.id = chain.at " +
	"WHERE k.merged_into IS NOT NULL AND NOT (" + taskOpenK + ") AND chain.depth < 50), " +
	"carrier(id, target) AS (SELECT id, at FROM (SELECT id, at, MAX(depth) FROM chain GROUP BY id)) "

// byCarrier joins rows of a task (its id in col) to t, the task that carries its work (itself unless merged), as a task merged into
// another lives and closes with it.
func byCarrier(col sqltext.SQL) sqltext.SQL {
	return "LEFT JOIN carrier c ON c.id = " + col + " JOIN tasks t ON t.id = COALESCE(c.target, " + col + ") "
}

const taskBranchColumns = carriers + "SELECT b.task_id, b.repo, b.branch, b.tip, b.removed_tip, o.owner, " +
	"t.done_evidence IS NOT NULL AND t.discarded_by IS NULL, COALESCE(t.discarded_at, t.done_at, t.closed_at, 0) " +
	"FROM task_branches b JOIN tasks o ON o.id = b.task_id "

const (
	taskOpen  = "t.done_evidence IS NULL AND t.discarded_by IS NULL"
	taskOpenK = "k.done_evidence IS NULL AND k.discarded_by IS NULL"
)

// ClosedTaskBranches are the branches of closed tasks not yet removed, oldest task first. A task merged into another is read as the task
// that carries it (byCarrier) here and in every read below: its branches stay while that task is open.
func ClosedTaskBranches(q Q) ([]TaskBranch, error) {
	return taskBranches(q, taskBranchColumns+byCarrier("b.task_id")+"WHERE b.removed_at IS NULL AND NOT ("+taskOpen+") ORDER BY b.task_id, b.at")
}

// ReopenedTaskBranches are the branches of open tasks that a removal was marked on: a task reopened after its branches went.
func ReopenedTaskBranches(q Q) ([]TaskBranch, error) {
	return taskBranches(q, taskBranchColumns+byCarrier("b.task_id")+"WHERE (b.removed_tip != '' OR b.removed_at IS NOT NULL) AND "+taskOpen+" ORDER BY b.task_id, b.at")
}

func taskBranches(q Q, query sqltext.SQL) ([]TaskBranch, error) {
	return Collect[TaskBranch](q.Query(string(query)))(func(rows *sql.Rows) (TaskBranch, error) {
		var b TaskBranch
		err := rows.Scan(&b.Task, &b.Repo, &b.Branch, &b.Tip, &b.RemovedTip, &b.Owner, &b.Done, &b.ClosedAt)
		return b, err
	})
}

// HeldTaskBranches are the branches an open task recorded, by folder then branch: a closed task's branch of the same name is kept for it.
func HeldTaskBranches(q Q) (map[string]map[string]bool, error) {
	rows, err := q.Query(string(carriers + "SELECT b.repo, b.branch FROM task_branches b " + byCarrier("b.task_id") + "WHERE " + taskOpen))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]bool{}
	for rows.Next() {
		var repo, branch string
		if err := rows.Scan(&repo, &branch); err != nil {
			return nil, err
		}
		if out[repo] == nil {
			out[repo] = map[string]bool{}
		}
		out[repo][branch] = true
	}
	return out, rows.Err()
}

// ClosedCommits are the commits recorded for closed tasks, as a removal judges a branch's commits: Old, those of tasks closed by
// keptSince, whose branches may go whether they landed or not; Recent, by task, those of tasks done since, whose branches may go once
// all of their commits landed. A task discarded since keeps its commits out of both: a branch that holds one waits.
type ClosedCommits struct {
	Old    []gitrun.AuthoredCommit
	Recent map[int64][]gitrun.AuthoredCommit
}

// ClosedTaskCommits reads ClosedCommits, the keep starting at keptSince.
func ClosedTaskCommits(q Q, keptSince int64) (ClosedCommits, error) {
	out := ClosedCommits{Recent: map[int64][]gitrun.AuthoredCommit{}}
	rows, err := q.Query(string(carriers+"SELECT m.task_id, m.sha, m.author_date, m.author_email, m.subject, COALESCE(t.discarded_at, t.done_at, t.closed_at, 0) <= ?, "+
		"t.done_evidence IS NOT NULL AND t.discarded_by IS NULL FROM task_change_commits m "+byCarrier("m.task_id")+"WHERE NOT ("+taskOpen+")"), keptSince)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var c gitrun.AuthoredCommit
		var old, done bool
		if err := rows.Scan(&tid, &c.SHA, &c.Key.Date, &c.Key.Email, &c.Subject, &old, &done); err != nil {
			return out, err
		}
		switch {
		case old:
			out.Old = append(out.Old, c)
		case done:
			out.Recent[tid] = append(out.Recent[tid], c)
		}
	}
	return out, rows.Err()
}

// MarkTaskBranchRemoved records on b what its removal took: removedTip, when it removed one, and gone, when nothing of the branch is left
// to remove (removed_at is at).
func MarkTaskBranchRemoved(q Q, b TaskBranch, removedTip string, gone bool, at int64) error {
	var when any
	if gone {
		when = at
	}
	_, err := q.Exec("UPDATE task_branches SET removed_tip = CASE WHEN ? = '' THEN removed_tip ELSE ? END, removed_at = ? "+
		"WHERE task_id = ? AND repo = ? AND branch = ?", removedTip, removedTip, when, b.Task, b.Repo, b.Branch)
	return err
}

// ClearTaskBranchRemoved clears the removal marked on b: its reopened task has the branch again.
func ClearTaskBranchRemoved(q Q, b TaskBranch) error {
	_, err := q.Exec("UPDATE task_branches SET removed_tip = '', removed_at = NULL WHERE task_id = ? AND repo = ? AND branch = ?", b.Task, b.Repo, b.Branch)
	return err
}

// LiveTaskBranch is the newest live branch recorded for an open task, the one a handoff carries to its next agent; false when it has none.
func LiveTaskBranch(q Q, task int64) (TaskBranch, bool, error) {
	b := TaskBranch{Task: task}
	err := q.QueryRow("SELECT repo, branch, tip FROM task_branches WHERE task_id = ? AND removed_tip = '' AND removed_at IS NULL ORDER BY at DESC, rowid DESC LIMIT 1", task).Scan(&b.Repo, &b.Branch, &b.Tip)
	if errors.Is(err, sql.ErrNoRows) {
		return b, false, nil
	}
	return b, err == nil, err
}

// TaskReopenMark distinguishes a reopened task from its previous open lifetime.
func TaskReopenMark(q Q, task int64) (int64, error) {
	var mark int64
	err := q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE kind = 'reopen_task' AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ?", task).Scan(&mark)
	return mark, err
}
