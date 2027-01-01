package db

import "database/sql"

// BegunBy reports whether this holder began the task after its last release.
func BegunBy(q Q, tid int64, agent string) (bool, error) {
	var one int
	err := q.QueryRow(string("SELECT 1 FROM events WHERE kind = 'task_begin' AND agent = ? AND "+eventTask+" = ?"+SinceRelease("?")+" LIMIT 1"), agent, tid, tid).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// DeliveredTo reports a task delivery to agent since the task last became due again.
func DeliveredTo(q Q, tid int64, agent string) (bool, error) {
	after, err := resetAfter(q, tid)
	if err != nil {
		return false, err
	}
	requests, err := TaskRequests(q, tid)
	if err != nil {
		return false, err
	}
	for _, request := range requests {
		if request.ID > after && request.Target == agent && request.Kind.String == "task" && request.DeliveredAt.Valid {
			return true, nil
		}
	}
	return false, nil
}
