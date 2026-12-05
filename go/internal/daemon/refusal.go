package daemon

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/taskboard/handoff"
)

// noteRefusal keeps, as the turn that ended on it is applied, that the agent's account refused its model for want of usage credits:
// the fact every account pick reads. Read with the model the agent runs now, so a later change of model is not blamed for it.
func noteRefusal(q db.Q, home, agent string, log func(string, ...any)) {
	acct, at, ok, err := handoff.CreditsRefused(q, agent)
	if err == nil && ok {
		err = team.RefuseModelOf(q, home, agent, acct, at)
	}
	if err != nil {
		log("model refusals: %s's refused turn: %v", agent, err)
	}
}
