package nodes

import (
	"encoding/json"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/macask"
	"github.com/handline/handline/go/protocol/rpc"
)

// macosAsk keeps a row of the macOS permission windows a runner's command raised, sent on the runner's own link.
func (r *Registry) macosAsk(c *rpc.Conn, p map[string]any) (any, error) {
	node := r.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.macos_ask is a runner's own call, on its link", "node", "")
	}
	b, err := json.Marshal(p["row"])
	var row macask.Row
	if err != nil || json.Unmarshal(b, &row) != nil || row.Ref == "" {
		return nil, rpc.BadRequestError("row is the runner's row of macOS permission windows", "row", rpc.InvalidParams)
	}
	row.Command = macask.Capped(row.Command)
	known, err := db.MacAskKnown(r.DB, node, row.Ref)
	if err != nil {
		return nil, err
	}
	if row.Agent != "" && !known { // a row the master has goes on to its end, the agent's session there or not
		if err := r.onNode(row.Agent, node); err != nil {
			return nil, err
		}
	}
	if r.MacAsk != nil {
		if err := r.MacAsk(node, row); err != nil {
			return nil, err
		}
	}
	return map[string]any{}, nil
}
