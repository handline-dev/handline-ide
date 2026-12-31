package db

import (
	"database/sql"
	"errors"
)

// TaskOfRequest is the task a delivery request tells, 0 when the request is no task's.
func TaskOfRequest(q Q, rid int64) (int64, error) {
	var task int64
	err := q.QueryRow("SELECT task_id FROM task_requests WHERE request_id = ? LIMIT 1", rid).Scan(&task)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return task, err
}
