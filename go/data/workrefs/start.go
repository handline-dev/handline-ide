package workrefs

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// A commit report that was on its way when a task was started looks like one made for it. So each explicit start through a runner gets a
// new token (db.SetStartToken), which the runner stamps on what it reads after it learned it; a report is of the start only when it carries the token.

// Starts is the start token of each agent whose session on node made its start, by agent.
func Starts(q db.Q, node string) (map[string]string, error) {
	type start struct{ agent, token string }
	found, err := db.Collect[start](q.Query("SELECT a.agent, a.start_token FROM node_sessions s JOIN agent_state a ON a.agent = s.agent AND a.start_session = s.session "+
		"WHERE s.node = ? AND s.session != '' AND a.start_token IS NOT NULL", node))(func(rows *sql.Rows) (start, error) {
		var s start
		err := rows.Scan(&s.agent, &s.token)
		return s, err
	})
	starts := make(map[string]string, len(found))
	for _, s := range found {
		starts[s.agent] = s.token
	}
	return starts, err
}

// NoteStartReport keeps sha as the commit the claim's work was at in a report stamped with token, when token is the one of agent's
// current start in session. Any other report changes nothing.
func NoteStartReport(q db.Q, task, claim int64, agent, session, token, sha string) error {
	_, err := q.Exec("UPDATE task_refs SET start_token = ?, start_sha = ? WHERE task = ? AND claim = ? AND closed_at IS NULL "+
		"AND EXISTS (SELECT 1 FROM agent_state WHERE agent = ? AND current_task = ? AND start_token = ? AND start_session = ? AND start_session != '')",
		token, sha, task, claim, agent, task, token, session)
	return err
}

// ReportedSinceStart is whether agent's runner reported task's current claim at sha after agent's current explicit start of task: the
// proof that sha is what that start's worktree held, not a report from before it. False without one, as on a runner too old to say.
func ReportedSinceStart(q db.Q, agent string, task int64, sha string) (bool, error) {
	var reported bool
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM tasks t JOIN task_refs r ON r.task = t.id AND r.claim = t.claim "+
		"JOIN agent_state a ON a.agent = ? AND a.current_task = t.id AND a.start_token = r.start_token WHERE t.id = ? AND r.start_sha = ?)", agent, task, sha).Scan(&reported)
	return reported, err
}
