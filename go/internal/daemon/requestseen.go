package daemon

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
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
		if err := markEndedRequests(tx, person, marks); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": "ended requests are marked seen"}, nil
	})
}

func markEndedRequests(q db.Q, person string, marks map[int64]int64) error {
	for task, at := range marks {
		if err := db.RaiseCursor(q, db.ResultSeenKey(person, task), at); err != nil {
			return err
		}
	}
	return nil
}
