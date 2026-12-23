package team

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// SpareWorktree is a pool folder no agent may need: its holder agent is gone (Gone), or is a temp idle since a closed session.
type SpareWorktree struct {
	Path, Repo, Holder string
	Gone               bool
}

// SpareWorktrees are the unpinned pool folders whose holder agent no longer exists, and those of a temp not hired for a task whose session
// closed before closedBefore (unix seconds).
func SpareWorktrees(q db.Q, closedBefore int64) ([]SpareWorktree, error) {
	return db.Collect[SpareWorktree](q.Query(string(`SELECT w.path, w.repo, w.holder, a.id IS NULL FROM worktree_folders w
		LEFT JOIN agents a ON 'a' || a.id = w.holder LEFT JOIN agent_state s ON s.agent = w.holder
		WHERE w.holder IS NOT NULL AND COALESCE(w.pinned_to, '') = '' AND (a.id IS NULL OR (`+TempSQL("a")+
		` AND a.hired_for IS NULL AND s.closed_at > 0 AND s.closed_at < ?)) ORDER BY w.path`), closedBefore))(
		func(rows *sql.Rows) (s SpareWorktree, err error) {
			return s, rows.Scan(&s.Path, &s.Repo, &s.Holder, &s.Gone)
		})
}

// WorktreesBut are the worktrees every agent but agent records as the one it works in, as recorded.
func WorktreesBut(q db.Q, agent string) ([]string, error) {
	return db.Collect[string](q.Query("SELECT worktree FROM agent_state WHERE agent != ? AND COALESCE(worktree, '') != ''", agent))(
		func(rows *sql.Rows) (wt string, err error) { return wt, rows.Scan(&wt) })
}
