package sessionrpc

import (
	"database/sql"
	"strings"

	"github.com/handline/handline/go/protocol/rpc"
)

// workspaceMove is workspace.move: the project moves to another machine of the cluster, answered once it moved or was refused (MoveWorkspace).
func (e *Env) workspaceMove(c *rpc.Conn, params map[string]any) (any, error) {
	ws, _ := params["workspace"].(string)
	if strings.TrimSpace(ws) == "" {
		return nil, rpc.BadParam("workspace is a workspace's key or name", "workspace")
	}
	to, _ := params["machine"].(string)
	if strings.TrimSpace(to) == "" {
		return nil, rpc.BadParam("machine is a machine's node id, as node.status lists them", "machine")
	}
	said, err := e.MoveWorkspace(ws, to)
	if err != nil {
		return nil, err
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) { return map[string]any{"accepted": true, "said": said}, nil })
}

// workspaceMoveCancel is workspace.move.cancel: a move still waiting for its agents ends with the project where it was.
func (e *Env) workspaceMoveCancel(c *rpc.Conn, params map[string]any) (any, error) {
	ws, _ := params["workspace"].(string)
	if strings.TrimSpace(ws) == "" {
		return nil, rpc.BadParam("workspace is a workspace's key or name", "workspace")
	}
	if err := e.CancelWorkspaceMove(ws); err != nil {
		return nil, err
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) { return map[string]any{"accepted": true}, nil })
}
