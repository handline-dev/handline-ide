package daemon

import (
	"database/sql"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/kit/store"
)

// readDeadlineRecheck is how often the read deadline setting is read again: each read asks for it, and config.yaml is a file.
const readDeadlineRecheck = 10 * time.Second

// guardReads puts the read_deadline setting on the board's reads: a read past it is cancelled and logged with its statement.
func guardReads(db *sql.DB, cfg Config) {
	var limit, checked atomic.Int64 // nanoseconds; Unix nanoseconds of the last read of the setting
	store.Guard(db, func() time.Duration {
		now := time.Now().UnixNano()
		if last := checked.Load(); now-last >= int64(readDeadlineRecheck) && checked.CompareAndSwap(last, now) {
			d, err := time.ParseDuration(config.ReadDeadline.Of(cfg.Home))
			if err != nil {
				d = 0
			}
			limit.Store(int64(d))
		}
		return time.Duration(limit.Load())
	}, func(stmt string, ran time.Duration) {
		cfg.Log("  board: a read ran %s past the read deadline and was cancelled: %s", ran.Round(time.Millisecond), stmt)
	})
}
