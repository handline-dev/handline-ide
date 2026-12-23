package rpc

import "github.com/handline/handline/go/kit/paths"

// OptBool is params[key] as a bool, false when absent; anything but a bool is a bad request.
func OptBool(params map[string]any, key string) (bool, error) {
	v, has := params[key]
	if !has {
		return false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, BadParam(key+" is true or false", key)
	}
	return b, nil
}

// AgentNamed is the agent params' agent names under home: a bad request when none is named, not_found when no such agent exists.
func AgentNamed(home string, params map[string]any) (string, error) {
	name, _ := params["agent"].(string)
	if name == "" {
		return "", BadParam("agent is a name", "agent")
	}
	for _, n := range paths.ListAgents(home) {
		if n == name {
			return name, nil
		}
	}
	err := NotFoundError("no such agent: " + name)
	err.Data = map[string]any{"what": "agent", "name": name}
	return "", err
}
