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
	held   int // the rows with an id up to lastID when last read; a different count means pruning, or a store attached since
	found  usage.WeekLog
}

// At is what the accounts' weeks used as of now, from the samples of the week before it.
func (c *WeekLog) At(q db.Q, now int64) (usage.WeekUse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// The ids a read has passed are a cursor only while the rows up to it are the rows it saw: pruning every row restarts the ids, and a
	// store attached late brings rows with ids below it. Either changes the count, and the log starts over.
	var n int
	if err := q.QueryRow("SELECT COUNT(*) FROM usage_samples WHERE id <= ?", c.lastID).Scan(&n); err != nil {
		return c.found.At(now), err
	}
	if n != c.held {
		c.lastID, c.found = 0, usage.WeekLog{}
	}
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
	if err := rows.Err(); err != nil {
		return c.found.At(now), err
	}
	if err := q.QueryRow("SELECT COUNT(*) FROM usage_samples WHERE id <= ?", c.lastID).Scan(&c.held); err != nil {
		c.lastID, c.held, c.found = 0, 0, usage.WeekLog{} // the next read starts over
		return c.found.At(now), err
	}
	return c.found.At(now), nil
}
