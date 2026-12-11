package reads

import (
	"sync"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
)

// EarlyResets keeps each account's latest early reset of its week between reads, each read looking only at the samples written since.
// The zero value is ready.
type EarlyResets struct {
	mu     sync.Mutex
	lastID int64
	found  usage.EarlyResets
}

// Latest is each account's latest early reset in the week before now, by account; one with none is absent.
func (c *EarlyResets) Latest(q db.Q, now int64) (map[string]usage.EarlyReset, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// +ts: by id, not by the index on ts, which reads the whole week again each time.
	rows, err := q.Query("SELECT id, account, ts, COALESCE(windows, ''), logged_out FROM usage_samples WHERE id > ? AND +ts >= ? ORDER BY id",
		c.lastID, now-usage.WeekS)
	if err != nil {
		return c.found.Latest(), err
	}
	defer rows.Close()
	for rows.Next() {
		var id, at int64
		var account, windows string
		var out bool
		if err := rows.Scan(&id, &account, &at, &windows, &out); err != nil {
			return c.found.Latest(), err
		}
		c.lastID = id
		c.found.Add(account, at, windows, out)
	}
	return c.found.Latest(), rows.Err()
}
