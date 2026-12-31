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
	row, err := e.StartTaskMove(taskmove.Request{Task: task, Person: c.Caller.Actor(), From: from, To: to, CallerNode: callerNode, RequestID: requestID})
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
	row, err := e.StartTaskMove(taskmove.Request{Agent: agent, Person: c.Caller.Actor(), From: from, To: to, RequestID: requestID})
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
