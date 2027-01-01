package sessionrpc

import (
	"database/sql"
	"strings"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/protocol/rpc"
)

// workspaceMove is workspace.move: the project's move to another machine of the cluster begins and its action is answered at once (StartMove),
// or, with wait, the call is answered once it moved or was refused.
func (e *Env) workspaceMove(c *rpc.Conn, params map[string]any) (any, error) {
	ws, _ := params["workspace"].(string)
	if strings.TrimSpace(ws) == "" {
		return nil, rpc.BadParam("workspace is a workspace's key or name", "workspace")
	}
	to, _ := params["machine"].(string)
	if strings.TrimSpace(to) == "" {
		return nil, rpc.BadParam("machine is a machine's node id, as node.status lists them", "machine")
	}
	requestID, _ := params["request_id"].(string)
	action, end, err := e.StartMove(ws, to, requestID)
	if wait, _ := params["wait"].(bool); wait || action == nil {
		if err != nil {
			return nil, err
		}
		answer := map[string]any{"accepted": true, "action": action, "said": saidOf(action)}
		if wait && end != nil {
			said, err := end()
			if err != nil {
				return nil, err
			}
			answer["said"] = said
		}
		return c.Effect(func(*sql.Tx) (map[string]any, error) { return answer, nil })
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "action": action, "said": saidOf(action)}, nil
	})
}

// workspaceMoveCancel is the cancel of a move (action.cancel calls it): a move not yet committed ends with the project where it was.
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

// workspaceMoveNow is workspace.move.now: a move waiting for its agents' turns stops the turns still running, each agent writes its handoff
// note, and the move goes on. A turn is stopped as agent.move_now stops one, in the caller's name.
func (e *Env) workspaceMoveNow(c *rpc.Conn, params map[string]any) (any, error) {
	ws, _ := params["workspace"].(string)
	if strings.TrimSpace(ws) == "" {
		return nil, rpc.BadParam("workspace is a workspace's key or name", "workspace")
	}
	if e.InterruptTerminal == nil {
		return nil, rpc.Refused("There is no terminal to stop the turns in.", "state", "")
	}
	if err := e.MoveWorkspaceNow(ws, func(agent string) error { return e.InterruptTerminal(c, agent) }); err != nil {
		return nil, err
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) { return map[string]any{"accepted": true}, nil })
}

// actionDismiss is action.dismiss: a finished action no longer shows as its subject's last action.
func (e *Env) actionDismiss(c *rpc.Conn, params map[string]any) (any, error) {
	id, ok := rpc.AsInt(params["action"])
	if !ok || id < 1 {
		return nil, rpc.BadParam("action is an action's id, as last_action gives it", "action")
	}
	if err := e.DismissAction(id); err != nil {
		return nil, err
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) { return map[string]any{"accepted": true}, nil })
}

// saidOf is the sentence an answer that names a move's action carries: what the action says, once it has ended, else that it began.
func saidOf(action map[string]any) string {
	if said, _ := action["said"].(string); said != "" {
		return said
	}
	return "The move has begun."
}

// registerMoves serves workspace.move, workspace.move.now and action.dismiss, each when its port is there.
func (e *Env) registerMoves(s *rpc.Server) {
	if e.TaskPlaces != nil {
		s.Register("task.places", rpc.Method{Read: true, Handler: e.taskPlaces})
	}
	if e.StartTaskMove != nil {
		s.Register("task.move", rpc.Method{Waits: true, Handler: e.taskMove})
	}
	if e.MoveTaskNow != nil && e.CancelTaskMove != nil {
		s.Register("task.move_now", rpc.Method{Handler: e.moveNowOf(false)})
		s.Register("task.move_cancel", rpc.Method{Handler: e.moveCancelOf(false)})
		s.Register("agent.device.move_now", rpc.Method{Handler: e.moveNowOf(true)})
		s.Register("agent.device.move_cancel", rpc.Method{Handler: e.moveCancelOf(true)})
	}
	if e.AgentPlaces != nil {
		s.Register("agent.places", rpc.Method{Read: true, Handler: e.agentPlaces})
		s.Register("agent.device.move", rpc.Method{Waits: true, Handler: e.agentDeviceMove})
	}
	if e.StartMove != nil {
		s.Register("workspace.move", rpc.Method{Waits: true, Handler: e.workspaceMove})
	}
	if e.MoveWorkspaceNow != nil {
		s.Register("workspace.move.now", rpc.Method{Handler: e.workspaceMoveNow})
	}
	if e.DismissAction != nil {
		s.Register("action.dismiss", rpc.Method{Handler: e.actionDismiss})
	}
}

// CancelMoveAction is action.cancel of a move, which only an owner may do, for the workspace the action is about.
func (e *Env) CancelMoveAction(c *rpc.Conn, row actions.Row) (any, error) {
	if c.Caller.Role != "owner" {
		return nil, rpc.Refused("Only an owner can cancel a move.", "role", "")
	}
	return e.workspaceMoveCancel(c, map[string]any{"workspace": row.Subject})
}
