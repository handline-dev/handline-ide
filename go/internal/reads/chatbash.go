package reads

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/actor"
)

var bashRowsSQL = actor.PersonSQL("requester") + " AND kind = 'say' AND body LIKE '!%' AND typed_at IS NOT NULL"

// BashLine is a founder's ! line: who it went to, and whether it has landed.
type BashLine struct {
	ID     int64
	Agent  string
	Landed bool
}

// BashLines are the founder's ! lines sent or landed from second since on: one may wait in the queue long before it runs.
func BashLines(q *sql.DB, since int64) ([]BashLine, error) {
	rows, err := q.QueryContext(context.Background(), string("SELECT id, target, landed_at IS NOT NULL FROM requests WHERE MAX(ts, COALESCE(landed_at, 0)) >= ? AND "+bashRowsSQL+" ORDER BY id"), since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BashLine
	for rows.Next() {
		var l BashLine
		if err := rows.Scan(&l.ID, &l.Agent, &l.Landed); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// sessionTypedInto is the session a ! line was typed into: as it recorded, else the one the agent had started by then.
func (e *Env) sessionTypedInto(agent string, r row) (string, error) {
	if s := r.str("typed_session"); s != "" {
		return s, nil
	}
	starts, err := query(e.DB, "SELECT session_id FROM session_starts WHERE agent = ? AND ts <= ? AND session_id IS NOT NULL ORDER BY id DESC LIMIT 1", agent, r.i("typed_at"))
	if err != nil || len(starts) == 0 {
		return "", err
	}
	return starts[0].str("session_id"), nil
}

// pairBash gives each command the ! line that ran it, by position, 0 for none: lines in order take the commands recorded between their typing
// and their landing, the oldest first, since a session runs queued lines in order. A line that never landed has no pair.
func pairBash(sent []row, commands []transcript.Bash) []int64 {
	pairs := make([]int64, len(commands))
	for _, r := range sent {
		if !r.set("landed_at") {
			continue
		}
		for i, c := range commands {
			if pairs[i] == 0 && c.At >= r.i("typed_at") && c.At <= r.i("landed_at") {
				pairs[i] = r.i("id")
				break
			}
		}
	}
	return pairs
}

func bashItemOf(c transcript.Bash, request int64) map[string]any {
	item := map[string]any{"id": c.ID, "at": ts(c.At), "kind": "bash", "command": c.Command, "done": c.Done}
	if c.Done {
		item["stdout"], item["stderr"] = c.Stdout, c.Stderr
		if c.Dropped > 0 {
			item["dropped_lines"] = c.Dropped
		}
	}
	if request != 0 {
		item["request"] = request
	}
	return item
}
