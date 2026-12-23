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
