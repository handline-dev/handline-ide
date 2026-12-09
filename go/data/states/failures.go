package states

import (
	"fmt"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
)

// MaxFailures is how long a streak of the agent's own failures (starts, wakes, turns, handoffs) runs before it stalls.
const MaxFailures = 3

// Fail counts one failure of the agent's own and stalls it once the streak reaches MaxFailures, as StallIfDue says.
func Fail(q db.Q, agent string, kind verdict.StuckKind, what, why string) (n int64, stalled bool, err error) {
	if _, err = db.CountFailure(q, agent); err != nil {
		return 0, false, err
	}
	return StallIfDue(q, agent, kind, what, why)
}

// StallIfDue is the one stall path of the failure streak: once it has reached MaxFailures the agent stalls as kind ("" for none) with
// "<n> <what>: <why>", why also kept as the stall's fact. n is the streak. A stall already raised is left as it says.
func StallIfDue(q db.Q, agent string, kind verdict.StuckKind, what, why string) (n int64, stalled bool, err error) {
	row, err := db.GetAgentState(q, agent)
	if err != nil || row == nil {
		return 0, false, err
	}
	if row.Failures < MaxFailures || row.State == Stalled {
		return row.Failures, false, nil
	}
	detail := fmt.Sprintf("%d %s", row.Failures, what)
	var facts map[string]string
	if why != "" {
		detail += ": " + why
		facts = map[string]string{"why": why}
	}
	return row.Failures, true, db.SetStalled(q, agent, string(kind), detail, facts)
}
