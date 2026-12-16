package db

// LastSession is an agent's last session: the worktree recorded for it, when its conversation began (a resumed one's first start; 0 when
// that start is not kept), and when it closed, 0 while it runs.
type LastSession struct {
	Agent, Worktree string
	Began, Closed   int64
}

// LastSessions is every agent's last session.
func LastSessions(q Q) ([]LastSession, error) {
	rows, err := q.Query(`SELECT a.agent, COALESCE(a.worktree, ''), COALESCE((
		SELECT MIN(f.ts) FROM session_starts l JOIN session_starts f ON f.agent = l.agent AND f.resumed = 0 AND (f.id = l.id OR f.session_id = l.session_id)
		WHERE l.id = (SELECT MAX(id) FROM session_starts WHERE agent = a.agent)), 0), COALESCE(a.closed_at, 0) FROM agent_state a`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LastSession
	for rows.Next() {
		var s LastSession
		if err := rows.Scan(&s.Agent, &s.Worktree, &s.Began, &s.Closed); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ConversationBegan is when the conversation with that session id was started fresh, 0 when no such start is kept.
func ConversationBegan(q Q, session string) (int64, error) {
	var ts int64
	err := q.QueryRow("SELECT COALESCE(MIN(ts), 0) FROM session_starts WHERE resumed = 0 AND session_id = ?", session).Scan(&ts)
	return ts, err
}

// DeskFolders is the worktree folders the board keeps: those given to agents, and those pinned to someone's own work.
func DeskFolders(q Q) (given, pinned []string, err error) {
	rows, err := q.Query("SELECT path, pinned_to IS NOT NULL FROM worktree_folders")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var path string
		var kept bool
		if err := rows.Scan(&path, &kept); err != nil {
			return nil, nil, err
		}
		if kept {
			pinned = append(pinned, path)
		} else {
			given = append(given, path)
		}
	}
	return given, pinned, rows.Err()
}
