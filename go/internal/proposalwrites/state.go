package proposalwrites

import (
	"fmt"
	"time"
)

// The state of a proposal, written only by Prop.move: it takes the step the table allows from the state the proposal is in and refuses
// any other, and clears what belonged to the state it leaves. The steps are drawn in docs/reference.md. Applying is stored before the
// first effect, so Approved after a restart means nothing began, and Applying means the daemon stopped in the middle (recover.go).
type state string

const (
	stateOpen        state = "proposed"
	stateApproved    state = "approved"
	stateWaitingTurn state = "applying" // the word the apps read: held until the turns of the agents it touches end
	stateApplying    state = "in_progress"
	stateInterrupted state = "interrupted"
	stateApplied     state = "applied"
	stateRejected    state = "rejected"
	stateWithdrawn   state = "withdrawn"
)

type event string

const (
	eventAllow    event = "allow"    // the owner's Allow or Run
	eventReject   event = "reject"   // the owner's Deny
	eventWithdraw event = "withdraw" // the proposer or the owner takes it back
	eventHold     event = "hold"     // an agent it touches is in a turn
	eventBegin    event = "begin"    // the first effect is next
	eventDone     event = "done"     // applied
	eventRefuse   event = "refuse"   // not applied, with why: it waits for the owner again
	eventCut      event = "cut"      // the apply ended without an answer: the daemon stopped, or it failed in the middle
	eventFound    event = "found"    // what was cut is found applied
	eventReopen   event = "reopen"   // what was cut is found not applied, or cannot be known
)

var allStates = []state{stateOpen, stateApproved, stateWaitingTurn, stateApplying, stateInterrupted, stateApplied, stateRejected, stateWithdrawn}
var allEvents = []event{eventAllow, eventReject, eventWithdraw, eventHold, eventBegin, eventDone, eventRefuse, eventCut, eventFound, eventReopen}

// steps is the table: the state an event leads to from each state. A pair that is not in it is refused.
var steps = map[state]map[event]state{
	stateOpen:        {eventAllow: stateApproved, eventReject: stateRejected, eventWithdraw: stateWithdrawn},
	stateApproved:    {eventHold: stateWaitingTurn, eventBegin: stateApplying, eventWithdraw: stateWithdrawn},
	stateWaitingTurn: {eventBegin: stateApplying, eventWithdraw: stateWithdrawn},
	stateApplying:    {eventDone: stateApplied, eventRefuse: stateOpen, eventCut: stateInterrupted},
	stateInterrupted: {eventFound: stateApplied, eventReopen: stateOpen},
}

// waitKeys are what a held proposal keeps while it waits for turns to end.
var waitKeys = []string{"waiting_on", "waiting_since", "apply_now", "apply_now_esc"}

func (p *Prop) state() state { return state(p.str("state")) }

// startOpen is the state a proposal is written down in.
func (p *Prop) startOpen() { p.set("state", string(stateOpen)) }

// move takes the step event leads to from the state p is in; a pair the table lacks changes nothing and says so.
func (p *Prop) move(ev event) error {
	from := p.state()
	to, ok := steps[from][ev]
	if !ok {
		return fmt.Errorf("proposal %s is %s: it cannot take the step %s", p.id(), from, ev)
	}
	p.set("state", string(to))
	switch to {
	case stateOpen:
		p.popAll(waitKeys...)
		p.popAll("verdict", "decided") // the approval went with it: only the owner's next Allow applies it
		if ev == eventRefuse {
			p.pop("note") // only a reopened card keeps the owner's note
		}
	case stateApproved:
		p.pop("error")
	case stateApplying, stateApplied, stateRejected:
		p.popAll(waitKeys...)
	case stateWithdrawn:
		p.popAll(waitKeys...)
		p.set("decided", time.Now().Unix())
	}
	if to == stateApplied {
		p.set("applied", time.Now().Unix())
		p.pop("error")
	}
	return nil
}

func (p *Prop) popAll(keys ...string) {
	for _, k := range keys {
		p.pop(k)
	}
}

// pending is whether a proposal at this state still waits to be applied or withdrawn.
func (s state) pending() bool {
	switch s {
	case stateOpen, stateApproved, stateWaitingTurn, stateApplying, stateInterrupted:
		return true
	}
	return false
}

// word is the state as a sentence says it.
func (s state) word() string {
	if s == stateApplying {
		return "being applied"
	}
	return string(s)
}

// holdsApproval is whether a proposal at this state (a file's word) is an approval that holds: held for turns, being applied or applied.
func holdsApproval(st string) bool {
	switch state(st) {
	case stateApproved, stateWaitingTurn, stateApplying, stateInterrupted, stateApplied:
		return true
	}
	return false
}

// outcomeWord is the word a settled refusal carries for a file's state: what the apps know. An approval being carried on is "applying".
func outcomeWord(st string) string {
	switch state(st) {
	case stateApplying, stateInterrupted:
		return string(stateWaitingTurn)
	}
	return st
}
