package supervisor

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
)

// The waits of a task on the agent that is to do it, and on what holds that agent: a cause is attached only to words the condition produced.

// behindWait is the wait of task tid for the task its agent works on. A task that is itself the current one waits for what holds the
// agent, when something typed does.
func (e *Env) behindWait(q db.Q, agent string, tid int64) (why, on string, cause *hold.Cause) {
	cur, _ := ok2(db.CurrentTask(q, agent))
	if cur == tid && !must(db.Begun(q, tid)) {
		if held := e.queuedHold(agent); held.WaitCause() != nil {
			return held.Clause(), waitOn(held.Kind), held.WaitCause()
		}
	} else if cur != 0 && cur != tid {
		cause = &hold.Cause{Kind: hold.BehindTask, Task: cur}
	}
	state := must(db.ChildWait(q, agent))
	if state == "" {
		state = must(db.BlockWait(q, agent))
	}
	if state == "" {
		state = "still open"
	}
	return fmt.Sprintf("behind T%d, which %s holds (%s)", cur, addr.Ref(agent), state), "owner", cause
}

// waitOn is the one word of a wait on the hold kind (Task.waiting.on).
func waitOn(kind hold.Kind) string {
	switch kind {
	case hold.UsageWall:
		return "wall"
	case hold.CPULimit, hold.DevicesBusy:
		return "full"
	}
	return "owner"
}

// queuedHold is what holds agent's start of a task it has not begun: none under the pause, which holds it first.
func (e *Env) queuedHold(agent string) hold.Reason {
	if e.Paused != nil && len(e.Paused()) > 0 {
		return hold.Reason{}
	}
	return e.liveHold(agent)
}

// yieldToHold is wait, or the wait on what holds agent when wait's words name no condition of their own.
func (e *Env) yieldToHold(agent string, wait ownerWaits) ownerWaits {
	if !wait.yields {
		return wait
	}
	held := e.queuedHold(agent)
	if cause := held.WaitCause(); cause != nil {
		return ownerWaits{why: held.Clause(), on: waitOn(held.Kind), cause: cause}
	}
	return wait
}

func (e *Env) liveHold(agent string) hold.Reason {
	if e.LiveHold == nil {
		return hold.Reason{}
	}
	return e.LiveHold(agent)
}

// ownerWaits is the owner's own part of a task's wait: the words, the one word for them, the typed cause of the condition that produced
// them, whether the owner looks able, and whether the words leave the wait to what holds the agent (yieldToHold).
type ownerWaits struct {
	why, on      string
	cause        *hold.Cause
	able, yields bool
}

// ownerWait is the owner's own part of a task's wait, for the task's request req (nil when the task is queued with none): the daemon's
// gates (agentGate), then its offline device, then its subagents running past its turn (SubagentWait) or a running owner, each a queue
// unless req is send-now, the one kind typed mid-turn.
func (e *Env) ownerWait(q db.Q, agent string, req *db.Request, now int64) ownerWaits {
	if why, able, note := e.agentGate(q, agent, now); why != "" {
		wait := ownerWaits{why: why, on: e.ownerCause(q, agent), able: able, yields: note.symptom, cause: note.cause}
		// A start or wake the hold refused says so in the hold's own words (FailedReason).
		if held := e.queuedHold(agent); held.WaitCause() != nil && strings.Contains(why, held.Text()) {
			wait.on, wait.cause = waitOn(held.Kind), held.WaitCause()
		}
		if wait.cause != nil { // the live read knows since when
			if live := e.queuedHold(agent).WaitCause(); live != nil && live.Kind == wait.cause.Kind && live.Device == wait.cause.Device {
				wait.cause = live
			}
		}
		return wait
	}
	// What a device that went offline last said of its turn is stale.
	if held := e.queuedHold(agent); held.Kind == hold.DeviceOffline {
		return ownerWaits{why: held.Clause(), on: waitOn(held.Kind), cause: held.WaitCause()}
	}
	sendNow := req != nil && req.SendNow.Valid
	if why := e.SubagentWait(agent, now); why != "" && !sendNow {
		return ownerWaits{why: why + "; it is told when they end", on: "owner"}
	}
	if !sendNow && e.midTurn(agent) {
		return ownerWaits{why: addr.Ref(agent) + " is mid-turn; it is told when the turn ends", on: "owner"}
	}
	return ownerWaits{why: states.Ready, on: "owner", able: true, yields: true}
}
