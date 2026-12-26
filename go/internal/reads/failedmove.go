package reads

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/handline/handline/go/data/db"
)

// FailedMoveOf is AgentView.move_failed: the newest move of agent that could not run (to, reason, at), nil once a move landed or a
// session started after it.
func FailedMoveOf(q db.Q, agent string) (any, error) {
	var payload string
	var at int64
	err := q.QueryRow("SELECT payload, ts FROM events WHERE agent = ? AND kind = ? "+
		"AND id > COALESCE((SELECT MAX(id) FROM events WHERE agent = ? AND kind = 'moved_account'), 0) "+
		"AND ts >= COALESCE((SELECT MAX(ts) FROM session_starts WHERE agent = ?), 0) ORDER BY id DESC LIMIT 1",
		agent, db.MoveFailedKind, agent, agent).Scan(&payload, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p struct{ To, Reason string }
	if json.Unmarshal([]byte(payload), &p) != nil {
		return nil, nil
	}
	reason := []rune(p.Reason)
	if len(reason) > 1000 {
		reason = reason[:1000]
	}
	return map[string]any{"to": p.To, "reason": string(reason), "at": time.Unix(at, 0).UTC().Format("2006-01-02T15:04:05Z")}, nil
}
