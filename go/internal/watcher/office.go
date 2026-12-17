package watcher

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/kit/actor"
)

// Office is the office topic: office.changed whenever a workspace's office moves to a new version (a change, an undo, a reset or a restore), with whether an arrangement is set aside.
type Office struct {
	seen map[int64]int64
}

func (*Office) Name() string { return "office" }

func (*Office) Tables() []string { return []string{"office_layouts"} }

func (o *Office) Scan(q *sql.DB, emit Emit) error {
	rows, err := q.QueryContext(context.Background(), "SELECT workspace, version, change, by, said, aside IS NOT NULL FROM office_layouts ORDER BY workspace")
	if err != nil {
		return err
	}
	defer rows.Close()
	now := map[int64]int64{}
	var changed []stream.Entry
	for rows.Next() {
		var ws, version int64
		var change sql.NullInt64
		var by, said string
		var aside bool
		if err := rows.Scan(&ws, &version, &change, &by, &said, &aside); err != nil {
			return err
		}
		now[ws] = version
		if o.seen != nil && o.seen[ws] != version {
			var id any
			if change.Valid {
				id = change.Int64
			}
			changed = append(changed, stream.Entry{Topic: "office", Type: "office.changed",
				Data: map[string]any{"workspace": actor.Key(actor.Workspace, ws), "version": version, "change": id, "by": by, "said": said, "aside": aside}})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	o.seen = now
	for _, e := range changed {
		if _, err := emit(e); err != nil {
			return err
		}
	}
	return nil
}
