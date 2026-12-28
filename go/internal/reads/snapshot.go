package reads

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	"github.com/handline/handline/go/kit/store"
)

// Snapshot reads the board from one point in time: its own connection to the file, held in one read transaction (a WAL snapshot) for
// the length of a read, so what a scan reads in several steps is one state, not the board moving between the steps.
type Snapshot struct {
	pool *sql.DB
}

// Read runs fn on the board as of one moment, and tells it the stream cursor of that moment: every event up to it is in what fn reads,
// so a client whose own read began at or after that cursor holds all a change made from it says. A board with no file (in memory) is read
// as it is.
func (s *Snapshot) Read(src *sql.DB, fn func(q *sql.DB, cursor int64) error) (err error) {
	ctx := context.Background()
	if s.pool == nil {
		var file string
		var seq int
		var name string
		if err := src.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
			return err
		}
		if file == "" {
			return fn(src, 0)
		}
		pool, err := store.OpenReader(src, (&url.URL{Scheme: "file", Path: file, RawQuery: "mode=ro&_pragma=busy_timeout(10000)"}).String()) // the path is escaped: a ? or # in it is not read as options; the stores of src are attached to it
		if err != nil {
			return err
		}
		pool.SetMaxOpenConns(1) // the one connection that holds the transaction
		pool.SetConnMaxIdleTime(time.Minute)
		s.pool = pool
	}
	if _, err := s.pool.ExecContext(ctx, "BEGIN"); err != nil {
		s.drop()
		return err
	}
	defer func() {
		if _, e := s.pool.ExecContext(ctx, "COMMIT"); e != nil {
			s.drop() // a connection left inside its transaction would fail every later BEGIN
			if err == nil {
				err = fmt.Errorf("end the read snapshot: %w", e)
			}
		}
	}()
	var cursor int64
	if err := s.pool.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) FROM stream_log").Scan(&cursor); err != nil {
		return err
	}
	return fn(s.pool, cursor)
}

// drop closes the pool, so the next read opens a fresh connection.
func (s *Snapshot) drop() {
	s.pool.Close()
	s.pool = nil
}
