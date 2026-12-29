package store

import (
	"database/sql"
	"weak"
)

// Trace calls fn with every statement db queries from now on, so a test can ask SQLite how it runs what the code really sends.
func Trace(db *sql.DB, fn func(query string)) {
	if v, ok := guards.Load(weak.Make(db)); ok {
		v.(*guard).trace.Store(&fn)
	}
}
