package lifecycle

import "github.com/handline/handline/go/data/db"

// startedSince is whether a session of the agent announced itself (its start hook) after the given time.
func (r *Reconciler) startedSince(agent string, since int64) bool {
	ts, ok, err := db.LastEventTS(r.Q, agent, "SessionStart")
	return err == nil && ok && ts > since
}
