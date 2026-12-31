package team

import "github.com/handline/handline/go/data/db"

// SetAgentDevicePick keeps node as the machine a person picked for agent (its key), "" for Automatic.
func SetAgentDevicePick(q db.Q, agent, node string) error {
	_, err := q.Exec("UPDATE agents SET device_pick = NULLIF(?, '') WHERE 'a' || id = ?", node, agent)
	return err
}

// AgentDevicePick is the machine a person picked for agent (its key), "" for Automatic.
func AgentDevicePick(q db.Q, agent string) (string, error) {
	return textOrNone(q, "SELECT device_pick FROM agents WHERE 'a' || id = ?", agent)
}
