package daemon

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/protocol/rpc"
)

func (d *Daemon) ownTasksPreview(c *rpc.Conn, params map[string]any) (any, error) {
	node, _ := params["node"].(string)
	value, _ := params["value"].(string)
	if node == "" {
		return nil, rpc.BadParam("node is a machine's node id", "node")
	}
	if value != config.OwnTasksStandby && value != config.OwnTasksTogether && value != config.OwnTasksSolo {
		return nil, rpc.BadParam("value is standby, together or solo", "value")
	}
	if err := d.mayTakeBack(c, node); err != nil {
		return nil, err
	}
	known, err := team.NodeKnown(d.db, node)
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, rpc.NotFoundError("no such machine")
	}
	share, err := settingsreg.ShareOf(d.cfg.Home, d.db, node)
	if errors.Is(err, sql.ErrNoRows) || err == nil && share.Person == "" {
		return nil, rpc.NotFoundError("no person owns that machine")
	}
	if err != nil {
		return nil, err
	}
	if d.placer == nil {
		return nil, rpc.Refused("placement is unavailable", "node", "")
	}
	moves, err := d.placer.PreviewOwnTasks(share.Person, node, value)
	if err != nil {
		return nil, err
	}
	return map[string]any{"moves": moves}, nil
}
