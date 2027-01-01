package daemon

import (
	"database/sql"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/scheduler/sysres"
)

// stopOnMissingModel stops an agent whose newest turn was refused for a model its CLI or login does not have: the same start would be
// refused again, so no retry and no restart, and its card says which model and on which device.
func stopOnMissingModel(q *sql.DB, home, agent string) error {
	id, payload, found, err := db.LastEvent(q, agent, "StopFailure")
	if err != nil || !found || payload["error"] != verdict.ModelNotFound {
		return err
	}
	// A failure recorded late, after the agent started again, says nothing of it now.
	if since, _, err := db.LastActivityID(q, agent, []string{"SessionStart", "UserPromptSubmit", "Stop"}); err != nil || since > id {
		return err
	}
	model, err := team.NewRosterOn(q, home).Model(agent)
	if err != nil {
		return err
	}
	if model == "" {
		model = "Its model"
	}
	device := sysres.MachineName()
	if node, _ := payload["runner_login_node"].(string); node != "" {
		if device, err = db.NodeName(q, node, device); err != nil {
			return err
		}
	}
	why, _ := payload["error_details"].(string)
	_, _, err = sessionstate.Failed(q, agent, sessionstate.Cause{Kind: verdict.StuckModel, What: model + " is not available on " + device, Why: why})
	return err
}
