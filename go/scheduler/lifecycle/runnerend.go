package lifecycle

import (
	"fmt"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

// bareEndKey marks that agent's last session ended on a runner before it did any work: its next start is fresh from the handoff.
func bareEndKey(agent string) string { return "ended_bare:" + agent }

// bareEndS is how long a session on a runner must have lived since its launch for its end to count as an ordinary one.
const bareEndS = 10 * 60

// noteRunnerEnd is what a runner's word that a session's pane is bare means: a session that ended before it did any work (no turn's hook
// since its launch, and not alive for bareEndS) is a launch that failed. The conversation it resumed is not resumed again, so the next
// start is fresh from the handoff, and the end counts as a failed start, so a start that keeps dying stops and says so.
func (r *Reconciler) noteRunnerEnd(agent string, actions *[]string) error {
	launched, _, err := db.LastEventTS(r.Q, agent, "wake")
	if err != nil {
		return err
	}
	if r.now()-launched >= bareEndS {
		return r.ordinaryEnd(agent)
	}
	// Work shows as a turn's hook, or as a write of the agent's own to the board: hooks do not reach the main computer from every machine.
	if at, ok, err := db.LastEventOfTS(r.Q, agent, []string{"Stop", "UserPromptSubmit", "rpc_write"}); err != nil {
		return err
	} else if ok && at >= launched {
		return r.ordinaryEnd(agent)
	}
	if err := db.SetMeta(r.Q, bareEndKey(agent), "1"); err != nil {
		return err
	}
	stopped, raised, err := sessionstate.Failed(r.Q, agent, sessionstate.Cause{Kind: verdict.StuckWake, What: WakeStall, Why: "its session on a runner ended before it did anything"})
	if err != nil {
		return err
	}
	if raised {
		*actions = append(*actions, fmt.Sprintf("%s: STALLED after %d sessions that ended before doing anything", agent, stopped.StopTries))
	}
	return nil
}

// ordinaryEnd is the end of a session that did work: no count of failed starts is kept for it, and no fresh start is owed.
func (r *Reconciler) ordinaryEnd(agent string) error {
	if err := db.SetMeta(r.Q, bareEndKey(agent), ""); err != nil {
		return err
	}
	return r.started(agent)
}
