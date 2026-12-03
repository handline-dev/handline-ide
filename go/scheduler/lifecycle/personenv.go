package lifecycle

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// personEnv adds the variables a person set for agent (team.AgentEnv) to env, the session's. A variable Handline set itself (it differs
// from the caller's, from) stays Handline's.
func (l *Launcher) personEnv(agent string, from, env map[string]string) error {
	key, err := paths.AgentKeyIn(l.Q, agent)
	if err != nil || key == "" {
		return err
	}
	vars, err := team.AgentEnv(l.Q, key)
	if err != nil {
		return err
	}
	for k, v := range vars {
		if env[k] == from[k] {
			env[k] = v
		}
	}
	return nil
}
