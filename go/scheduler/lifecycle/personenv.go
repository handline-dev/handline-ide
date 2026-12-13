package lifecycle

import (
	"maps"
	"strconv"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/secrets"
)

// personEnv is the caller's environment, from, with the variables a person set for agent (team.AgentEnv) and then the founder's secrets
// in force for it over it: what the session's environment is built from, so every variable Handline sets after stays Handline's.
func (l *Launcher) personEnv(agent string, from map[string]string) (map[string]string, error) {
	key, err := paths.AgentKeyIn(l.Q, agent)
	if err != nil || key == "" {
		return from, err
	}
	if key, err = paths.KnowsAs(l.Q, key); err != nil { // a temp stands in for the agent it was hired from, and gets what is kept for it
		return nil, err
	}
	layers, err := team.EnvLayers(l.Q, key)
	if err != nil {
		return nil, err
	}
	ws := ""
	if id, ok, err := team.AgentWorkspace(l.Q, key); err != nil {
		return nil, err
	} else if ok {
		ws = strconv.FormatInt(id, 10)
	}
	kept, err := secrets.New(l.Home).Values(key, ws)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(from)
	if out == nil {
		out = map[string]string{}
	}
	for _, m := range append(layers, kept) {
		maps.Copy(out, m)
	}
	return out, nil
}
