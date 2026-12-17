package reads

import (
	"sync"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
)

// WeekLog keeps what the accounts' weeks used between reads, each read looking only at the samples written since.
// The zero value is ready.
type WeekLog struct {
	mu     sync.Mutex
	lastID int64
	found  usage.WeekLog
}

// At is what the accounts' weeks used as of now, from the samples of the week before it.
func (c *WeekLog) At(q db.Q, now int64) (usage.WeekUse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// +ts: by id, not by the index on ts, which reads the whole week again each time.
	rows, err := q.Query("SELECT id, account, ts, COALESCE(windows, ''), logged_out FROM usage_samples WHERE id > ? AND +ts >= ? ORDER BY id",
		c.lastID, now-usage.WeekS)
	if err != nil {
		return c.found.At(now), err
	}
	defer rows.Close()
	for rows.Next() {
		var id, at int64
		var account, windows string
		var out bool
		if err := rows.Scan(&id, &account, &at, &windows, &out); err != nil {
			return c.found.At(now), err
		}
		c.lastID = id
		c.found.Add(account, at, windows, out)
	}
	return c.found.At(now), rows.Err()
}
