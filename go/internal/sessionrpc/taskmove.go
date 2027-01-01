package sessionrpc

import (
	"database/sql"
	"strings"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// StartTaskMove starts a person's task move and returns its recorded action.
type StartTaskMove func(taskmove.Request) (actions.Row, error)

func (e *Env) taskPlaces(c *rpc.Conn, params map[string]any) (any, error) {
	task, ok := rpc.AsInt(params["task"])
	if !ok || task <= 0 {
		return nil, rpc.BadParam("task is a task number", "task")
	}
	return e.TaskPlaces(task, c.Caller.Actor())
}

func (e *Env) taskMove(c *rpc.Conn, params map[string]any) (any, error) {
	if !actor.IsPerson(c.Caller.Actor()) || (c.Caller.Kind != "person" && c.Caller.Kind != "device") {
		return nil, rpc.Refused("Only a person can move a task.", "role", "")
	}
	task, ok := rpc.AsInt(params["task"])
	if !ok || task <= 0 {
		return nil, rpc.BadParam("task is a task number", "task")
	}
	from, ok := params["from"].(string)
	if !ok {
		return nil, rpc.BadParam("from is a machine or an empty string", "from")
	}
	to, _ := params["to"].(string)
	if strings.TrimSpace(to) == "" {
		return nil, rpc.BadParam("to names the machine", "to")
	}
	requestID, _ := params["request_id"].(string)
	if strings.TrimSpace(requestID) == "" {
		return nil, rpc.BadParam("request_id is required", "request_id")
	}
	callerNode := ""
	if to == "this" {
		var err error
		callerNode, err = e.moveCallerNode(c)
		if err != nil {
			return nil, err
		}
		if callerNode == "" {
			return nil, rpc.Refused("This device cannot run work.", "device", "")
		}
	}
	now, _ := params["now"].(bool)
	row, err := e.StartTaskMove(taskmove.Request{Task: task, Person: c.Caller.Actor(), From: from, To: to, CallerNode: callerNode, RequestID: requestID,
		Now: now, Interrupt: e.interruptFor(c)})
	if err != nil {
		return nil, err
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "action": row.Listed()}, nil
	})
}

func (e *Env) agentPlaces(c *rpc.Conn, params map[string]any) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	return e.AgentPlaces(agent, c.Caller.Actor())
}

func (e *Env) agentDeviceMove(c *rpc.Conn, params map[string]any) (any, error) {
	if !actor.IsPerson(c.Caller.Actor()) || (c.Caller.Kind != "person" && c.Caller.Kind != "device") {
		return nil, rpc.Refused("Only a person can pick an agent's device.", "role", "")
	}
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	from, ok := params["from"].(string)
	if !ok {
		return nil, rpc.BadParam("from is a machine or an empty string", "from")
	}
	to, _ := params["to"].(string)
	if strings.TrimSpace(to) == "" {
		return nil, rpc.BadParam("to names the machine or automatic", "to")
	}
	requestID, _ := params["request_id"].(string)
	if strings.TrimSpace(requestID) == "" {
		return nil, rpc.BadParam("request_id is required", "request_id")
	}
	now, _ := params["now"].(bool)
	row, err := e.StartTaskMove(taskmove.Request{Agent: agent, Person: c.Caller.Actor(), From: from, To: to, RequestID: requestID,
		Now: now, Interrupt: e.interruptFor(c)})
	if err != nil {
		return nil, err
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "action": row.Listed()}, nil
	})
}

func (e *Env) moveCallerNode(c *rpc.Conn) (string, error) {
	if c.Caller.Kind != "device" {
		return joined.NodeIDOf(e.Home), nil
	}
	device, _ := c.Caller.Info["device"].(string)
	return team.NodeOfDevice(e.DB, device)
}

// interruptFor is the call that presses Esc on an agent's turn in the caller's name, as session.interrupt does; nil without a terminal.
func (e *Env) interruptFor(c *rpc.Conn) func(agent string) error {
	if e.InterruptTerminal == nil {
		return nil
	}
	return func(agent string) error { return e.InterruptTerminal(c, agent) }
}

// moveFor answers task.move_now, task.move_cancel and their agent.device forms: who may say it, and the task or agent the move is of.
func (e *Env) moveFor(c *rpc.Conn, params map[string]any, agentForm bool) (task int64, agent string, err error) {
	if !actor.IsPerson(c.Caller.Actor()) || (c.Caller.Kind != "person" && c.Caller.Kind != "device") {
		return 0, "", rpc.Refused("Only a person can move a task.", "role", "")
	}
	if rid, _ := params["request_id"].(string); strings.TrimSpace(rid) == "" {
		return 0, "", rpc.BadParam("request_id is required", "request_id")
	}
	if agentForm {
		agent, err = rpc.AgentNamed(e.Home, params)
		return 0, agent, err
	}
	task, ok := rpc.AsInt(params["task"])
	if !ok || task <= 0 {
		return 0, "", rpc.BadParam("task is a task number", "task")
	}
	return task, "", nil
}

func (e *Env) moveNowOf(agentForm bool) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, params map[string]any) (any, error) {
		task, agent, err := e.moveFor(c, params, agentForm)
		if err != nil {
			return nil, err
		}
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if err := e.MoveTaskNow(tx, task, agent, c.Caller.Actor(), c.Caller.Role == "owner", e.interruptFor(c)); err != nil {
				return nil, err
			}
			return map[string]any{"accepted": true}, nil
		})
	}
}

func (e *Env) moveCancelOf(agentForm bool) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, params map[string]any) (any, error) {
		task, agent, err := e.moveFor(c, params, agentForm)
		if err != nil {
			return nil, err
		}
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if err := e.CancelTaskMove(tx, task, agent, c.Caller.Actor(), c.Caller.Role == "owner"); err != nil {
				return nil, err
			}
			return map[string]any{"accepted": true}, nil
		})
	}
}

// CancelMoveActionOf is action.cancel of a task's or an agent's device move: the same cancel as task.move_cancel, for the person who began it
// or an owner, while the move still waits for the turn.
func (e *Env) CancelMoveActionOf(c *rpc.Conn, row actions.Row) (any, error) {
	if !actor.IsPerson(c.Caller.Actor()) || (c.Caller.Kind != "person" && c.Caller.Kind != "device") {
		return nil, rpc.Refused("Only a person can cancel a move.", "role", "")
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if err := e.CancelMoveRow(tx, row, c.Caller.Actor(), c.Caller.Role == "owner"); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	})
}
