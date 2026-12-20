package db

import (
	"database/sql"

	"github.com/handline/handline/go/kit/gitrun"
)

// A task's branches are every branch a finish recorded its change on (task_branches): they live while the task is open, and the daemon
// removes them once it is closed (housekeeping.TaskBranches).

// TaskBranch is one branch recorded for a task, with what its removal reads of the task.
type TaskBranch struct {
	Task              int64
	Repo, Branch, Tip string
	RemovedTip        string // the tip removed, "" while nothing was
	Owner             string // the task's assignee, whose person's GitHub origin's copy is removed as
	Done              bool   // done, not discarded or merged into another
	ClosedAt          int64  // when it was done or discarded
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

const taskBranchColumns = "SELECT b.task_id, b.repo, b.branch, b.tip, b.removed_tip, t.owner, " +
	"t.done_evidence IS NOT NULL AND t.discarded_by IS NULL, COALESCE(t.discarded_at, t.done_at, t.closed_at, 0) " +
	"FROM task_branches b JOIN tasks t ON t.id = b.task_id "

const taskOpen = "t.done_evidence IS NULL AND t.discarded_by IS NULL"

// ClosedTaskBranches are the branches of closed tasks not yet removed, oldest task first.
func ClosedTaskBranches(q Q) ([]TaskBranch, error) {
	return taskBranches(q, taskBranchColumns+"WHERE b.removed_at IS NULL AND NOT ("+taskOpen+") ORDER BY b.task_id, b.at")
}

// ReopenedTaskBranches are the branches of open tasks that a removal was marked on: a task reopened after its branches went.
func ReopenedTaskBranches(q Q) ([]TaskBranch, error) {
	return taskBranches(q, taskBranchColumns+"WHERE (b.removed_tip != '' OR b.removed_at IS NOT NULL) AND "+taskOpen+" ORDER BY b.task_id, b.at")
}

func taskBranches(q Q, query string) ([]TaskBranch, error) {
	return Collect[TaskBranch](q.Query(query))(func(rows *sql.Rows) (TaskBranch, error) {
		var b TaskBranch
		err := rows.Scan(&b.Task, &b.Repo, &b.Branch, &b.Tip, &b.RemovedTip, &b.Owner, &b.Done, &b.ClosedAt)
		return b, err
	})
}

// HeldTaskBranches are the branches an open task recorded, by folder then branch: a closed task's branch of the same name is kept for it.
func HeldTaskBranches(q Q) (map[string]map[string]bool, error) {
	rows, err := q.Query("SELECT b.repo, b.branch FROM task_branches b JOIN tasks t ON t.id = b.task_id WHERE " + taskOpen)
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

// ClosedKeys are the author keys of the commits recorded for closed tasks, as a removal judges a branch's commits: Old, those of tasks
// closed by keptSince, whose branches may go whether they landed or not; Recent, by task, those of tasks done since, whose branches
// may go once all of their commits landed. A task discarded since keeps its commits out of both: a branch that holds one waits.
type ClosedKeys struct {
	Old    map[gitrun.AuthorKey]bool
	Recent map[int64][]gitrun.AuthorKey
}

// ClosedTaskKeys reads ClosedKeys, the keep starting at keptSince.
func ClosedTaskKeys(q Q, keptSince int64) (ClosedKeys, error) {
	out := ClosedKeys{Old: map[gitrun.AuthorKey]bool{}, Recent: map[int64][]gitrun.AuthorKey{}}
	rows, err := q.Query("SELECT c.task_id, c.author_date, c.author_email, COALESCE(t.discarded_at, t.done_at, t.closed_at, 0) <= ?, "+
		"t.done_evidence IS NOT NULL AND t.discarded_by IS NULL FROM task_change_commits c JOIN tasks t ON t.id = c.task_id WHERE NOT ("+taskOpen+")", keptSince)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var k gitrun.AuthorKey
		var old, done bool
		if err := rows.Scan(&tid, &k.Date, &k.Email, &old, &done); err != nil {
			return out, err
		}
		switch {
		case old:
			out.Old[k] = true
		case done:
			out.Recent[tid] = append(out.Recent[tid], k)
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
