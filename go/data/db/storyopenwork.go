package db

// OpenWork returns a request's open work, deepest descendants first.
func (s Story) OpenWork(request int64) ([]int64, error) {
	rows, err := s.Q.Query(`WITH RECURSIVE ancestors(id, parent) AS (
		SELECT id, parent_task FROM tasks WHERE request = ? AND id != ? AND done_evidence IS NULL AND discarded_by IS NULL
		UNION ALL SELECT ancestors.id, tasks.parent_task FROM ancestors JOIN tasks ON tasks.id = ancestors.parent
	) SELECT id FROM ancestors GROUP BY id ORDER BY COUNT(*) DESC, id`, request, request)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
