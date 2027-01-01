package hooks

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

// startProofs are the hook events that say the agent's own session runs.
var startProofs = set("SessionStart", "UserPromptSubmit", "Stop")

// endStop ends the agent's stop record when the event is its session's own proof that it runs: a session that started, took a prompt or
// ended a turn. A StopFailure or a SessionEnd is none, and a subagent's Stop says nothing of the agent's own session.
func endStop(q db.Q, agent, event string, raw map[string]any, at int64) error {
	if id, _ := raw["agent_id"].(string); id != "" || !startProofs[event] {
		return nil
	}
	_, err := sessionstate.StartedAt(q, agent, at)
	return err
}
