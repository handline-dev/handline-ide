// Package promptrows is the reads of prompt_blocks a waiting ask needs: the open row of an ask, and the open rows of the asks a call
// waits on, to find those no call took back.
package promptrows

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Ask is an open row's id and the key of the ask it was opened for, "" for none.
type Ask struct {
	ID  int64
	Ask string
}

// OpenOfAsk is the id of agent's open row of kind and source opened for ask and part (-1 for an ask of one part); 0 when there is none.
func OpenOfAsk(ctx context.Context, db *sql.DB, agent, kind, source, ask string, part int) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, "SELECT id FROM prompt_blocks WHERE agent = ? AND gone_at IS NULL AND kind = ? "+
		"AND json_extract(detail, '$.source') = ? AND json_extract(detail, '$.ask') = ? AND COALESCE(json_extract(detail, '$.part'), -1) = ?",
		agent, kind, source, ask, part).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// OpenAsks are the open rows of agent ("" for every agent) whose source is one of sources, by agent.
func OpenAsks(ctx context.Context, db *sql.DB, agent string, sources ...string) (map[string][]Ask, error) {
	list, err := json.Marshal(sources)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT agent, id, COALESCE(json_extract(detail, '$.ask'), '') FROM prompt_blocks "+
		"WHERE gone_at IS NULL AND (? = '' OR agent = ?) AND json_extract(detail, '$.source') IN (SELECT value FROM json_each(?))",
		agent, agent, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Ask{}
	for rows.Next() {
		var a string
		var k Ask
		if err := rows.Scan(&a, &k.ID, &k.Ask); err != nil {
			return nil, err
		}
		out[a] = append(out[a], k)
	}
	return out, rows.Err()
}
