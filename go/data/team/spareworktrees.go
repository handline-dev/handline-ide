package team

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
)

// SpareWorktree is a pool folder no agent may need: its holder agent is gone or it has none (Gone), or its holder is a temp idle since a
// closed session.
type SpareWorktree struct {
	Path, Repo, Holder string
	Gone               bool
	// IdleSince is when its holder's session closed, or when the folder was last used when there is no such session (unix seconds).
	IdleSince int64
}

// SpareWorktrees are the unpinned pool folders whose holder agent no longer exists, those of a temp not hired for a task whose session
// closed before closedBefore (unix seconds), and those with no holder (an adopted side worktree) last used before it.
func SpareWorktrees(q db.Q, closedBefore int64) ([]SpareWorktree, error) {
	return db.Collect[SpareWorktree](q.Query(string(`SELECT w.path, w.repo, COALESCE(w.holder, ''), a.id IS NULL, COALESCE(NULLIF(s.closed_at, 0), w.last_used, 0) FROM worktree_folders w
		LEFT JOIN agents a ON 'a' || a.id = w.holder LEFT JOIN agent_state s ON s.agent = w.holder
		WHERE COALESCE(w.pinned_to, '') = '' AND ((w.holder IS NULL AND w.last_used < ?) OR (w.holder IS NOT NULL AND (a.id IS NULL OR (`+TempSQL("a")+
		` AND a.hired_for IS NULL AND s.closed_at > 0 AND s.closed_at < ?)))) ORDER BY w.path`), closedBefore, closedBefore))(
		func(rows *sql.Rows) (s SpareWorktree, err error) {
			return s, rows.Scan(&s.Path, &s.Repo, &s.Holder, &s.Gone, &s.IdleSince)
		})
}

// WorktreesBut are the worktrees every agent but agent records as the one it works in, as recorded.
func WorktreesBut(q db.Q, agent string) ([]string, error) {
	return db.Collect[string](q.Query("SELECT worktree FROM agent_state WHERE agent != ? AND COALESCE(worktree, '') != ''", agent))(
		func(rows *sql.Rows) (wt string, err error) { return wt, rows.Scan(&wt) })
}

// ClosedTip is a branch tip recorded for a closed task: Done is false for a discarded one, Commits are those recorded for its change.
type ClosedTip struct {
	Task    int64
	Tip     string
	Done    bool
	Commits []gitrun.AuthoredCommit
}

// ClosedTaskTips are the tips recorded for closed tasks, by tip.
func ClosedTaskTips(q db.Q) (map[string][]ClosedTip, error) {
	rows, err := q.Query("SELECT DISTINCT b.task_id, b.tip, t.discarded_by IS NULL FROM task_branches b JOIN tasks t ON t.id = b.task_id " +
		"WHERE b.tip != '' AND (t.done_evidence IS NOT NULL OR t.discarded_by IS NOT NULL)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tips := map[string][]ClosedTip{}
	for rows.Next() {
		var c ClosedTip
		if err := rows.Scan(&c.Task, &c.Tip, &c.Done); err != nil {
			return nil, err
		}
		tips[c.Tip] = append(tips[c.Tip], c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for tip, cs := range tips {
		for i := range cs {
			if cs[i].Done {
				if cs[i].Commits, err = taskCommits(q, cs[i].Task); err != nil {
					return nil, err
				}
			}
		}
		tips[tip] = cs
	}
	return tips, nil
}

func taskCommits(q db.Q, task int64) ([]gitrun.AuthoredCommit, error) {
	return db.Collect[gitrun.AuthoredCommit](q.Query("SELECT sha, author_date, author_email, subject FROM task_change_commits WHERE task_id = ?", task))(
		func(rows *sql.Rows) (c gitrun.AuthoredCommit, err error) {
			return c, rows.Scan(&c.SHA, &c.Key.Date, &c.Key.Email, &c.Subject)
		})
}
