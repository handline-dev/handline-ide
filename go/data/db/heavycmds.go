package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ForgetAfter is how many cheap runs in a row forget a command learned heavy; ForgetIdle how long one is kept with no heavy run here,
// as one that only runs on lent Macs is never measured here again.
const (
	ForgetAfter = 3
	ForgetIdle  = 30 * 24 * time.Hour
)

// NoteCommandCost keeps what a run of command in workspace cost at at: a heavy run learns it (or keeps it, its cheap runs reset), a
// cheap run of a command learned heavy counts toward forgetting it, and the ForgetAfter-th forgets it. A cheap run of a command not
// learned writes nothing.
func NoteCommandCost(q *sql.DB, workspace int64, command string, heavy bool, at int64) error {
	ctx := context.Background()
	if heavy {
		_, err := q.ExecContext(ctx, "INSERT INTO heavy_commands(workspace, command, cheap, at) VALUES(?, ?, 0, ?) "+
			"ON CONFLICT(workspace, command) DO UPDATE SET cheap = 0, at = excluded.at", workspace, command, at)
		return err
	}
	var cheap int
	err := q.QueryRowContext(ctx, "SELECT cheap FROM heavy_commands WHERE workspace = ? AND command = ?", workspace, command).Scan(&cheap)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case cheap+1 >= ForgetAfter:
		_, err = q.ExecContext(ctx, "DELETE FROM heavy_commands WHERE workspace = ? AND command = ?", workspace, command)
	default:
		_, err = q.ExecContext(ctx, "UPDATE heavy_commands SET cheap = cheap + 1 WHERE workspace = ? AND command = ?", workspace, command)
	}
	return err
}

// HeavyCommands are the commands workspace learned are heavy at now, by name: those with a heavy run here within ForgetIdle.
func HeavyCommands(q *sql.DB, workspace int64, now time.Time) ([]string, error) {
	rs, err := q.QueryContext(context.Background(), "SELECT command FROM heavy_commands WHERE workspace = ? AND at >= ? ORDER BY command",
		workspace, now.Add(-ForgetIdle).Unix())
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var c string
		if err := rs.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rs.Err()
}
