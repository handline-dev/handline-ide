package daemon

import (
	"database/sql"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

func (d *Daemon) seenEndedRequests(c *rpc.Conn, params map[string]any) (any, error) {
	workspace := ""
	if value, ok := params["workspace"]; ok {
		var valid bool
		workspace, valid = value.(string)
		kind, _, parsed := actor.Parse(workspace)
		if !valid || !parsed || kind != actor.Workspace {
			return nil, rpc.BadParam("workspace is a workspace key", "workspace")
		}
	}
	person := c.Caller.Actor()
	env := d.readsEnv()
	marks, err := env.UnseenEnded(person, workspace)
	if err != nil {
		return nil, err
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		marked, err := markEndedRequests(tx, person, marks)
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": "ended requests are marked seen", "marked": marked}, nil
	})
}

func markEndedRequests(q db.Q, person string, marks map[int64]reads.EndedMark) ([]map[string]any, error) {
	marked := make([]map[string]any, 0, len(marks))
	for task, mark := range marks {
		for _, id := range []int64{task, mark.LastTask} {
			at, err := db.Cursor(q, db.ResultSeenKey(person, id))
			if err != nil {
				return nil, err
			}
			if at >= mark.At {
				goto next
			}
		}
		if err := db.RaiseCursor(q, db.ResultSeenKey(person, task), mark.At); err != nil {
			return nil, err
		}
		marked = append(marked, map[string]any{"task": task, "at": time.Unix(mark.At, 0).UTC().Format(time.RFC3339)})
	next:
	}
	return marked, nil
}
