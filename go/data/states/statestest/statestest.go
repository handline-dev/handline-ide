// Package statestest raises stops for tests that need an agent already stopped.
package statestest

import (
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

// Stalled stops agent with kind ("" is a handoff) and detail until a person is needed: once for a kind that needs one at once, else the
// tries it takes to reach MaxFailures. Facts are the stop's facts.
func Stalled(q db.Q, agent, kind, detail string, facts map[string]string) error {
	k := verdict.ParseStuckKind(kind)
	if k == verdict.StuckNone {
		k = verdict.StuckHandoff
	}
	for {
		row, _, err := sessionstate.Failed(q, agent, sessionstate.Cause{Kind: k, What: detail, Facts: facts})
		if err != nil || row.StopNeeded() {
			return err
		}
	}
}
