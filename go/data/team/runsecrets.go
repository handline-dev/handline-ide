package team

import (
	"strconv"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/secrets"
)

// RunSecretFiles is the file of each secret named that the owner keeps for agent's runs only (secrets.RunFiles), and the names not
// kept so yet, sorted: a run proposal naming one waits for it. A temp's runs get what is kept for the agent it was hired from.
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
