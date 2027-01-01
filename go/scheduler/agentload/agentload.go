// Package agentload finds which agent booted a simulator, from its simulator boots (simulator_runs): a simulator runs under launchd, not under
// the agent that booted it, so procload counts its memory to that agent.
package agentload

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// SimulatorNear is how far apart a simulator command's end and its simulator's start may be.
const SimulatorNear = 10 * 60

// SimulatorOf is the agent (its key) whose simulator command ended nearest to start, a simulator process's, and within SimulatorNear
// of it; "" for none: a simulator runs under launchd, not under the agent that booted it.
func SimulatorOf(q db.Q, start int64) (string, error) {
	var a string
	err := q.QueryRow("SELECT agent FROM simulator_runs WHERE ended BETWEEN ?1 - ?2 AND ?1 + ?2 ORDER BY ABS(ended - ?1) LIMIT 1",
		start, SimulatorNear).Scan(&a)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return a, err
}

// SimulatorsOf is every agent that may have booted the simulator that began at start: one whose simulator command ended within
// SimulatorNear of it.
func SimulatorsOf(q db.Q, start int64) ([]string, error) {
	return db.SimulatorAgents(q, start, SimulatorNear)
}
