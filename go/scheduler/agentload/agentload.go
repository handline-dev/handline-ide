// Package agentload finds which agent booted a simulator, from its heavy commands (heavy_runs): a simulator runs under launchd, not under
// the agent that booted it, so procload counts its memory to that agent.
package agentload

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// simulatorNear is how far apart a simulator command's end and its simulator's start may be.
const simulatorNear = 10 * 60

// SimulatorOf is the agent (its key) whose simulator command ended nearest to start, a simulator process's, and within simulatorNear
// of it; "" for none: a simulator runs under launchd, not under the agent that booted it.
func SimulatorOf(q db.Q, start int64) (string, error) {
	var a string
	err := q.QueryRow("SELECT agent FROM heavy_runs WHERE shape = '@simulator' AND ended BETWEEN ?1 - ?2 AND ?1 + ?2 ORDER BY ABS(ended - ?1) LIMIT 1",
		start, simulatorNear).Scan(&a)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return a, err
}
