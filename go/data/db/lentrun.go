package db

import (
	"context"
	"database/sql"
	"errors"
)

// NodeLend is node's own lend (NULL when it set none) and its person (NULL for the master's own row before it has one); both NULL
// for a machine with no row.
func NodeLend(q *sql.DB, node string) (lend sql.NullString, person sql.NullInt64, err error) {
	err = q.QueryRowContext(context.Background(), "SELECT lend, person FROM nodes WHERE id = ?", node).Scan(&lend, &person)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return lend, person, err
}

// HlUseCall is the tool_use id of agent's newest Bash call whose command names hl use, "" when its transcript holds none.
func HlUseCall(q *sql.DB, agent string) (string, error) {
	var id sql.NullString
	err := q.QueryRowContext(context.Background(), "SELECT json_extract(body, '$.tool_use.id') FROM transcript_events WHERE agent = ? "+
		"AND kind = 'tool_use' AND json_extract(body, '$.tool_use.tool') = 'Bash' "+
		"AND json_extract(body, '$.tool_use.input.command') LIKE '%hl use%' ORDER BY seq DESC LIMIT 1", agent).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return id.String, err
}
