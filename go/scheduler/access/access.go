// Package access is what the founder lets an agent's sessions do without asking: always-allowed commands and sandbox allowances
// (contract x-access).
package access

import "github.com/handline/handline/go/data/db"

// fresh is how many sessions of the agent started fresh, not resumed, after session_starts id after.
func fresh(q db.Q, agent string, after int64) (int, error) {
	var n int
	err := q.QueryRow("SELECT count(*) FROM session_starts WHERE agent = ? AND id > ? AND resumed = 0", agent, after).Scan(&n)
	return n, err
}

// lastFresh is the id of the agent's last fresh session start, 0 for none.
func lastFresh(q db.Q, agent string) (int64, error) {
	var id int64
	err := q.QueryRow("SELECT coalesce(max(id), 0) FROM session_starts WHERE agent = ? AND resumed = 0", agent).Scan(&id)
	return id, err
}
