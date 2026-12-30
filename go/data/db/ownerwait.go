package db

// OwnerWaitsOn reads the last owner-wait change of each task, including tasks that have since ended.
func OwnerWaitsOn(q Q) (map[int64]string, error) {
	rows, err := q.Query("SELECT e.agent, json_extract(e.payload, '$.task_id') FROM events e JOIN " +
		"(SELECT MAX(id) AS id FROM events WHERE kind = 'owner_wait' GROUP BY json_extract(payload, '$.task_id')) last ON e.id = last.id " +
		"WHERE json_extract(e.payload, '$.on') = 1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var task int64
		var agent string
		if err := rows.Scan(&agent, &task); err != nil {
			return nil, err
		}
		out[task] = agent
	}
	return out, rows.Err()
}
