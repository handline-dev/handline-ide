package sessionrpc

import (
	"strings"

	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// moveModel is a move's model, a model id of account's tool: a model goes with the account it runs on.
func moveModel(params map[string]any, account string) (string, error) {
	raw, given := params["model"]
	model, ok := raw.(string)
	switch {
	case !given || raw == nil:
		return "", nil
	case !ok || strings.TrimSpace(model) == "" || textsafe.HasUnsafe(model):
		return "", rpc.BadParam("model is a model id, as agent.options lists it in tool_models", "model")
	case account == "":
		return "", rpc.BadParam("a model goes with the account it runs on: name the account too", "model")
	}
	return strings.TrimSpace(model), nil
}

// askMove judges an agent's ask for a move as the owner's call would be, so the owner is never asked for one that cannot run.
func (e *Env) askMove(c *rpc.Conn, params map[string]any) error {
	account, _ := params["account"].(string)
	if account == "" {
		return rpc.BadParam("account is the account to move the agent to", "account")
	}
	model, err := moveModel(params, account)
	if err != nil {
		return err
	}
	resolved, err := c.ResolvedParams("agent.move", params)
	if err != nil {
		return err
	}
	agent, err := rpc.AgentNamed(e.Home, resolved)
	if err != nil {
		return err
	}
	if e.MoveRefusal != nil {
		why, err := e.MoveRefusal(agent, account, model)
		if err != nil {
			return err
		}
		if why != "" {
			return rpc.Refused(why, "move", "")
		}
	}
	return nil
}
