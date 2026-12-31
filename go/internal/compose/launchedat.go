package compose

import (
	"time"

	"github.com/handline/handline/go/data/db"
)

// launchedBeatsS is how long after a launch typed into a pane a heartbeat is about that launch: the runner sees what it started within it.
const launchedBeatsS = 15

// launchedAt is when a heartbeat is first about the session of agent's last launch: after its last wake, with time for the runner to see
// the launch. A heartbeat heard before it may be about the launch before.
func (p *Parts) launchedAt(agent string) time.Time {
	woke, _, _ := db.LastEventTS(p.db, agent, "wake")
	return time.Unix(woke+launchedBeatsS, 0)
}
