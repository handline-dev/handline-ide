package runner

import (
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/proctree"
)

// bareGrace is how long a session's pane may hold neither a CLI nor a Chat holder before the heartbeat says it ended: a pane is opened
// empty and its launch typed a moment later.
const bareGrace = time.Minute

// sessionEnded is whether the session of agent in pane handle has been bare for bareGrace: nothing runs under the pane's shell (its CLI
// or the launch that starts it) and no Chat holder serves the agent. Which processes run is this machine's to see; the main computer cannot.
// A pane whose process is unknown is not ended.
func (r *Runner) sessionEnded(agent string, s session, now time.Time) bool {
	if r.cfg.Term == nil {
		return false
	}
	pane := r.cfg.Term.PanePid(s.Handle)
	if pane <= 0 {
		return false
	}
	key := agent + "\x00" + s.Handle
	r.bareMu.Lock()
	defer r.bareMu.Unlock()
	if r.bare == nil {
		r.bare = map[string]time.Time{}
	}
	if runsUnder(pane) || holder.Alive(paths.ChatSocket(r.cfg.Home, agent)) {
		delete(r.bare, key)
		return false
	}
	since, seen := r.bare[key]
	if !seen {
		r.bare[key] = now
		return false
	}
	return now.Sub(since) >= bareGrace
}

// runsUnder is whether any process runs under pane (a descendant of it); true when the process table cannot be read, so nothing is ended
// on a reading that failed.
func runsUnder(pane int) bool {
	parent := proctree.Parents()
	if parent == nil {
		return true
	}
	for pid := range parent {
		if pid != pane && proctree.Under(parent, pid, pane) {
			return true
		}
	}
	return false
}
