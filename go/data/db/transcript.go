package db

import (
	"context"
	"database/sql"
)

// TranscriptParent finds the nearest preceding matching tool call, or the first following match if the child arrived first.
// It returns zero when the call is absent.
func TranscriptParent(q *sql.DB, agent, use string, childSeq int64) (seq, at int64, err error) {
	err = q.QueryRowContext(context.Background(), "SELECT seq, at FROM transcript_events WHERE agent = ? AND kind = 'tool_use' AND "+
		"json_extract(body, '$.tool_use.id') = ? ORDER BY seq >= ?, abs(seq - ?) LIMIT 1", agent, use, childSeq, childSeq).Scan(&seq, &at)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return seq, at, err
}
