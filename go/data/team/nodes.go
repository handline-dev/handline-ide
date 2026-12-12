package team

import "github.com/handline/handline/go/data/db"

// NodesByJoin is every machine's node id in the order they joined.
func NodesByJoin(q db.Q) ([]string, error) {
	return textColumn(q, "SELECT id FROM nodes ORDER BY joined_at, id")
}

// textColumn is the one text column query selects, row by row.
func textColumn(q db.Q, query string) ([]string, error) {
	rows, err := q.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
