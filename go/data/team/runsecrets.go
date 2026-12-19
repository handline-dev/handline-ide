package team

import (
	"strconv"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/secrets"
)

// RunSecretFiles is the file of each secret named that the owner keeps for agent's runs only (secrets.RunFiles), and the names not
// kept so, sorted: a run proposal naming one is refused, and an approved one fails to start. A temp's runs get what is kept for the agent it was hired from.
func RunSecretFiles(q db.Q, home, agent string, names []string) (files map[string]string, notKept []string, err error) {
	if len(names) == 0 {
		return nil, nil, nil
	}
	key, err := paths.AgentKeyIn(q, agent)
	if err != nil {
		return nil, nil, err
	}
	if key, err = paths.KnowsAs(q, key); err != nil {
		return nil, nil, err
	}
	ws := ""
	if id, ok, err := AgentWorkspace(q, key); err != nil {
		return nil, nil, err
	} else if ok {
		ws = strconv.FormatInt(id, 10)
	}
	return secrets.New(home).RunFiles(key, ws, names)
}

// SecretTarget is where a secret agent asks for is kept at scope (secrets.Agent or secrets.Workspace): the agent a temp was hired from
// for agent, its workspace's id for workspace; "" when the agent has no workspace.
func SecretTarget(q db.Q, agent, scope string) (string, error) {
	key, err := paths.KnowsAs(q, agent)
	if err != nil || scope == secrets.Agent {
		return key, err
	}
	id, ok, err := AgentWorkspace(q, key)
	if err != nil || !ok {
		return "", err
	}
	return strconv.FormatInt(id, 10), nil
}

// SecretsAt is when each secret kept at exactly scope and target, for runs only or for sessions, was set (unix seconds), by name.
func SecretsAt(home, scope, target string, runs bool) (map[string]int64, error) {
	all, err := secrets.New(home).List()
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, e := range all {
		if e.Scope == scope && e.Target == target && e.Runs == runs {
			out[e.Name] = e.SetAt
		}
	}
	return out, nil
}
