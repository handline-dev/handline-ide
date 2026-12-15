package db

import "database/sql"

// LimitRefusedSince is when a turn on acct last ended refused at a usage limit, after since; 0 for none. One refused for want of usage
// credits names no limit and is not one.
func LimitRefusedSince(q Q, acct string, since int64) (int64, error) {
	var at sql.NullInt64
	err := q.QueryRow("SELECT MAX(ts) FROM events WHERE account = ? AND ts > ? AND kind = 'StopFailure' AND json_valid(payload) "+
		"AND json_extract(payload, '$.limit') IS NOT NULL", acct, since).Scan(&at)
	return at.Int64, err
}

// LimitStopSince is whether a turn of agent ended refused at a usage limit at since or later.
func LimitStopSince(q Q, agent string, since int64) (bool, error) {
	var n int64
	err := q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND ts >= ? AND kind = 'StopFailure' AND json_valid(payload) "+
		"AND json_extract(payload, '$.limit') IS NOT NULL", agent, since).Scan(&n)
	return n > 0, err
}
