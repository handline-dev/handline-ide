package reads

import "github.com/handline/handline/go/protocol/rpc"

// promptList is prompt.list: the agent's open prompt, if the screen watch has refreshed it lately.
func (e *Env) promptList(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := e.named(params)
	if err != nil {
		return nil, err
	}
	p, err := e.openPrompt(name)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return map[string]any{"prompts": []any{}}, nil
	}
	return map[string]any{"prompts": []any{p}}, nil
}
