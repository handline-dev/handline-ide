package workrows

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// Holding is what an agent_state row says of the account an agent holds: the one it has now, the one a live wake reservation holds for it
// (Reserved, "" for none) and when its session closed (ClosedAt, 0 while one is open).
type Holding struct {
	Agent, Account, Reserved string
	ClosedAt                 int64
}

const holdingsSQL sqltext.SQL = "SELECT agent, COALESCE(account, ''), COALESCE(" + ReservedSQL + ", ''), COALESCE(closed_at, 0) FROM agent_state"

// Holdings is every agent's Holding, a reservation counting only when made since reservedSince.
func Holdings(q db.Q, reservedSince int64) ([]Holding, error) {
	rows, err := q.Query(string(holdingsSQL), reservedSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Holding
	for rows.Next() {
		var h Holding
		if err := rows.Scan(&h.Agent, &h.Account, &h.Reserved, &h.ClosedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
