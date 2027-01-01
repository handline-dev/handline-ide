package proposalwrites

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
)

// A change that renames or retires an agent with a session running is not refused: the proposal is held (WaitingTurn, with the agents
// in waiting_on), and SweepHeld, run each tick, closes each of those sessions once it is at its prompt, applies the change when none is
// left running, and starts again under its new name each agent the change renamed. The sweep also goes on with an approval a stopped
// daemon left (Approved) and finds out what a stop in the middle of an apply did (Applying, Interrupted).

// HeldPorts are the session calls SweepHeld makes.
type HeldPorts struct {
	Alive func(agent string) bool
	// Idle is whether the session is at its prompt: no turn running and no dialog open.
	Idle  func(agent string) bool
	Close func(agent string) (bool, string)
	// Interrupt ends the agent's running turn (Esc); the sweep calls it for a change the founder asked to apply now. Nil: not served.
	Interrupt func(agent string) (bool, string)
	Start     func(agent string) (bool, string)
}

// heldBy are the agents prop renames or retires that have a session running; none when the process table cannot be read, and the apply
// then refuses as before.
func (e *Env) heldBy(prop *Prop) []string {
	if e.Live == nil {
		return nil
	}
	live, ok := e.Live()
	if !ok {
		return nil
	}
	var out []string
	for _, it := range stepsOf(prop) {
		if k, a := it.kind(), it.str("agent"); (k == "rename" || k == "retire") && live[a] && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

func (e *Env) hold(prop *Prop, busy []string) error {
	if err := prop.move(eventHold); err != nil {
		return err
	}
	prop.set("waiting_on", strings.Join(busy, ","))
	prop.set("waiting_since", time.Now().Unix())
	return e.save(prop)
}

// SweepHeld carries each held change one step on; one proposal's failure is logged, not the sweep's.
func (e *Env) SweepHeld(p HeldPorts) error {
	for _, prop := range e.listing() {
		var err error
		switch {
		case prop.state() == stateWaitingTurn:
			err = e.carry(prop, p)
		case prop.state() == stateApproved, prop.state() == stateApplying, prop.state() == stateInterrupted:
			err = e.goOn(prop)
		case prop.state() == stateApplied && prop.str("start_agent") != "":
			err = e.retryStart(prop, p)
		default:
			continue
		}
		if err != nil {
			e.logf("  proposal: %s: %v", prop.id(), err)
		}
	}
	return e.dropSettledMarks()
}

// watchedBy are the agents whose sessions hold prop: those it waits on, and one it retires that started after the hold.
func watchedBy(prop *Prop) []string {
	watched := strings.Split(prop.str("waiting_on"), ",")
	for _, it := range stepsOf(prop) {
		if a := it.str("agent"); it.kind() == "retire" && !slices.Contains(watched, a) {
			watched = append(watched, a)
		}
	}
	return watched
}

func (e *Env) carry(prop *Prop, p HeldPorts) error {
	heldMu.Lock()
	defer heldMu.Unlock()
	cur, err := e.load(prop.id())
	if err != nil || cur == nil || cur.state() != stateWaitingTurn {
		return err // given up since it was listed
	}
	prop = cur
	waiting := strings.Split(prop.str("waiting_on"), ",")
	running, interrupted := false, false
	for _, a := range watchedBy(prop) {
		if a == "" || !p.Alive(a) {
			continue
		}
		running = true
		if !p.Idle(a) {
			if e.interruptDue(prop, p) {
				if ok, said := p.Interrupt(a); ok {
					TurnEnded(a) // an interrupted turn runs no Stop hook
					e.logf("  %s: turn interrupted so proposal %s can be applied now", a, prop.id())
				} else {
					e.logf("  %s: not interrupted for proposal %s: %s", a, prop.id(), said)
				}
				interrupted = true
			}
			continue
		}
		if ok, said := p.Close(a); ok {
			e.logf("  %s: closed so proposal %s can be applied", a, prop.id())
		} else {
			e.logf("  %s: not closed for proposal %s: %s", a, prop.id(), said)
		}
	}
	if interrupted {
		prop.set("apply_now_esc", time.Now().Unix())
		if err := e.save(prop); err != nil {
			return err
		}
	}
	if running {
		return nil // the next tick looks again
	}
	const tellProposer = true
	if err := e.begin(prop); err != nil {
		return err
	}
	if why := e.unapproved(prop); why != "" {
		const applied = false
		_, _, err := e.record(prop, applied, why, "", tellProposer)
		return err
	}
	ok, said, err := e.runApproved(prop)
	if err != nil {
		const tellProposer = true
		if ok, _, cerr := e.cut(prop, err, tellProposer); !ok {
			return cerr
		}
		return nil
	}
	var unstarted []string
	if ok {
		// An agent the change renamed has no session until it starts. The change itself stands: a start that is held or fails is the
		// agent's follow-up (start_*), not an apply failure.
		for _, it := range stepsOf(prop) {
			if it.kind() != "rename" {
				continue
			}
			key := paths.AgentKey(e.Home, it.str("agent")) // a rename keeps the key
			if key != "" && slices.Contains(waiting, key) {
				if started, why := p.Start(key); !started {
					prop.set("start_agent", key)
					prop.set("start_why", why)
					unstarted = append(unstarted, it.str("to"))
				}
			}
		}
	}
	if len(unstarted) > 0 {
		prop.set("start_state", startState(prop.str("start_why")))
	}
	// The approval message already carried the note.
	_, _, err = e.record(prop, ok, said, "", tellProposer)
	return err
}

// startState is "held" for a start the machine load put off, which the sweep retries by itself, and "failed" for any other reason.
func startState(why string) string {
	if hold.IsWaitText(why) {
		return "held"
	}
	return "failed"
}

// retryStart carries an applied change's follow-up on. An agent that is running (the founder forced the start) ends it. Otherwise a held
// start is made once the load allows, and one that fails for another reason turns the follow-up failed, which the sweep leaves to the
// founder's Start now.
func (e *Env) retryStart(prop *Prop, p HeldPorts) error {
	agent := prop.str("start_agent")
	ok, why := p.Alive(agent), ""
	if !ok && prop.str("start_state") == "held" {
		ok, why = p.Start(agent)
	}
	switch {
	case ok:
		prop.pop("start_agent")
		prop.pop("start_state")
		prop.pop("start_why")
	case why != "" && startState(why) == "failed":
		prop.set("start_state", "failed")
		prop.set("start_why", why)
	default:
		return nil // still held: the next tick looks again
	}
	return e.save(prop)
}

// interruptPause is how long a turn is given to end after an Esc before the sweep presses it again: a second Esc soon after the first
// opens Claude Code's rewind menu, which keeps the session from ever being idle.
var interruptPause = 30 * time.Second

// interruptDue is whether an apply-now proposal may have its busy turns interrupted now: once, then again only after interruptPause.
func (e *Env) interruptDue(prop *Prop, p HeldPorts) bool {
	if prop.str("apply_now") == "" || p.Interrupt == nil {
		return false
	}
	last, _ := strconv.ParseInt(prop.str("apply_now_esc"), 10, 64)
	return last == 0 || time.Since(time.Unix(last, 0)) >= interruptPause
}
