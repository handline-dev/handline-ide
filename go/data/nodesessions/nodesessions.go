// Package nodesessions is the statements on session_claims, the claim each session on a runner works on, and the read and the forgetting of
// the session an agent has there. It imports nothing of the daemon's own, so data/db can call it as well as what stands above data/db.
package nodesessions

import (
	"database/sql"
	"errors"
)

// Q is a database or a transaction.
type Q interface {
	Exec(query string, args ...any) (sql.Result, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Placed is the runner agent's session is on, its terminal and its id there. sql.ErrNoRows: it has none on a runner.
func Placed(q Q, agent string) (node, handle, session string, err error) {
	err = q.QueryRow("SELECT node, handle, session FROM node_sessions WHERE agent = ?", agent).Scan(&node, &handle, &session)
	return
}

// Unplace forgets the session agent had on a runner other than node, "" for any runner.
func Unplace(q Q, agent, node string) error {
	_, err := q.Exec("DELETE FROM node_sessions WHERE agent = ? AND node != ?", agent, node)
	return err
}

// SetClaim records the claim a runner's unique session is working on.
func SetClaim(q Q, session, node, agent string, task, claim int64) error {
	if session == "" || task == 0 {
		return nil
	}
	_, err := q.Exec("INSERT INTO session_claims(session, node, agent, task, claim) VALUES(?, ?, ?, ?, ?) ON CONFLICT(session) DO UPDATE SET node=excluded.node, agent=excluded.agent, task=excluded.task, claim=excluded.claim", session, node, agent, task, claim)
	return err
}

// Claim finds an open task's claim by the session that did the work.
func Claim(q Q, session, node, agent string) (task, claim int64, found bool, err error) {
	if session == "" {
		return 0, 0, false, nil
	}
	err = q.QueryRow("SELECT s.task, s.claim FROM session_claims s JOIN tasks t ON t.id = s.task WHERE s.session = ? AND s.node = ? AND s.agent = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL", session, node, agent).Scan(&task, &claim)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	return task, claim, err == nil, err
}

// TaskGiven forgets the claim agent's placed session had at another task than the one it is given now.
func TaskGiven(q Q, agent string, task int64) error {
	_, err := q.Exec("DELETE FROM session_claims WHERE task != ? AND session IN (SELECT session FROM node_sessions WHERE agent = ? AND session != '')", task, agent)
	return err
}

// OpenEnded forgets the claim session was opened for at task when agent was given another task meanwhile.
func OpenEnded(q Q, agent, session string, task int64) error {
	_, err := q.Exec(`DELETE FROM session_claims WHERE session = ? AND EXISTS
		(SELECT 1 FROM agent_state WHERE agent = ? AND current_task IS NOT NULL AND current_task != ?)`, session, agent, task)
	return err
}

// ClearEnded forgets the claims of ended tasks when their refs are swept.
func ClearEnded(q Q) error {
	_, err := q.Exec("DELETE FROM session_claims WHERE task IN (SELECT id FROM tasks WHERE done_evidence IS NOT NULL OR discarded_by IS NOT NULL)")
	return err
}
