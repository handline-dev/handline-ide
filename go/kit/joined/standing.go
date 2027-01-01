package joined

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
)

// Which computer is the main one, as one state machine on each computer (docs/several-machines.md section 4, which draws it; a test
// holds the drawing to steps). The state is one record in the protected store, written whole and at once and read at every start: the
// board cannot hold it, as the board itself moves. Step and Resume are its only writers.

// State is where this computer stands.
type State string

const (
	Main        State = "main"         // it keeps the board
	Stopping    State = "stopping"     // handing over: writes and work are stopping
	LastCopy    State = "last_copy"    // the last change is being copied
	HandingOver State = "handing_over" // the next one was told to take over
	Checking    State = "checking"     // no word from the next one: it takes no write until it knows
	Joined      State = "joined"       // a runner of another main computer
	TakingOver  State = "taking_over"  // a runner on its way to being the main computer
)

// Event is what happens to a computer's standing.
type Event string

const (
	HandoverAsked Event = "handover_asked" // another computer is made main
	Stopped       Event = "stopped"        // writes and work stopped
	Copied        Event = "copied"         // the next one holds the last change
	TookOver      Event = "took_over"      // the next one says it took over
	Failed        Event = "failed"         // the move did not finish: With.Why says why
	NoWord        Event = "no_word"        // the next one did not say how it ended
	Restarted     Event = "restarted"      // Handline restarted in the middle of handing over
	NewerFound    Event = "newer_found"    // a main computer above this one is there
	NoneFound     Event = "none_found"     // none is
	TakeOver      Event = "take_over"      // handed over to, or the main computer is long gone
	Restored      Event = "restored"       // the copy is this computer's board now
	Started       Event = "started"        // it is the main computer
)

// States and Events list every one, for the test over each pair.
var (
	States = []State{Main, Stopping, LastCopy, HandingOver, Checking, Joined, TakingOver}
	Events = []Event{HandoverAsked, Stopped, Copied, TookOver, Failed, NoWord, Restarted, NewerFound, NoneFound, TakeOver, Restored, Started}
)

type move struct {
	from  State
	event Event
}

// steps is each step: the state after an event in a state. A pair not here is refused (ErrNoStep).
var steps = map[move]State{
	{Main, HandoverAsked}:    Stopping,
	{Stopping, Stopped}:      LastCopy,
	{LastCopy, Copied}:       HandingOver,
	{HandingOver, TookOver}:  Joined,
	{Stopping, Failed}:       Main,
	{LastCopy, Failed}:       Main,
	{HandingOver, Failed}:    Main,
	{Stopping, NoWord}:       Checking, // its link ended: it may be taking over from its copy
	{LastCopy, NoWord}:       Checking,
	{HandingOver, NoWord}:    Checking,
	{Stopping, Restarted}:    Checking, // the next one takes over from its copy when the answer never comes
	{LastCopy, Restarted}:    Checking,
	{HandingOver, Restarted}: Checking,
	{Checking, Restarted}:    Checking,
	{Checking, NewerFound}:   Joined,
	{Checking, NoneFound}:    Main,
	{Main, NewerFound}:       Joined,
	{Joined, TakeOver}:       TakingOver,
	{TakingOver, Restored}:   TakingOver,
	{TakingOver, Started}:    Main,
	{TakingOver, Failed}:     Joined,
}

// StepOf is the state after event in from; false when there is no such step.
func StepOf(from State, event Event) (State, bool) {
	to, ok := steps[move{from, event}]
	return to, ok
}

// ErrNoStep is an event the computer's state has no step for.
var ErrNoStep = errors.New("no such step")

// Promotion is what a computer made the main one leaves for its first start as it: the number it takes, and the node that was main,
// whose sessions the board still has as its own.
type Promotion struct {
	Number int64  `json:"number"`
	From   string `json:"from,omitempty"`
}

// SetAside is a board a main computer set aside when a newer one outranked it: when, and the number that outranked it.
type SetAside struct {
	Since  int64 `json:"since"`
	Master int64 `json:"master"`
}

// Failure is a take over that did not finish, until the main computer is told of it.
type Failure struct {
	At  int64  `json:"at"`
	Why string `json:"why"`
}

// Lead is a take over whose copy is restored: the main computer this one joined, and what its first start as main applies.
type Lead struct {
	Master    Master    `json:"master"`
	Promotion Promotion `json:"promotion"`
}

// Standing is the record. Entering a state clears what belonged to the last one; SetAside and Untold belong to none.
type Standing struct {
	State State  `json:"state"`
	At    int64  `json:"at"`
	Why   string `json:"why,omitempty"`  // why the last move did not finish
	Node  string `json:"node,omitempty"` // the computer being handed over to

	Join      *Master    `json:"join,omitempty"`      // Joined: the main computer the home has yet to be made a runner of
	Lead      *Lead      `json:"lead,omitempty"`      // TakingOver, once restored
	Promotion *Promotion `json:"promotion,omitempty"` // Main: not yet written into the board

	SetAside *SetAside `json:"set_aside,omitempty"`
	Untold   *Failure  `json:"untold,omitempty"`
}

// With is what goes with an event.
type With struct {
	Why      string    // Failed
	Node     string    // HandoverAsked: the computer asking
	Join     *Master   // TookOver and NewerFound: the main computer to join
	Lead     *Lead     // Restored
	SetAside *SetAside // TookOver and NewerFound
}

const standingName = "standing"

// inFlight is whether s is a move under way, which the record alone knows. Main and Joined are what the home's credential says.
func inFlight(s State) bool {
	return s == Stopping || s == LastCopy || s == HandingOver || s == Checking || s == TakingOver
}

// settle is r's state with a stable one read from the credential, so the two never disagree.
func settle(home string, r Standing) Standing {
	if !inFlight(r.State) {
		r.State = Main
		if _, ok := Of(home); ok || r.Join != nil {
			r.State = Joined
		}
	}
	return r
}

// StandingOf is where home stands.
func StandingOf(home string) Standing {
	var r Standing
	if raw, ok := protected.New(home).Get(ns, standingName); ok {
		if json.Unmarshal([]byte(raw), &r) != nil {
			r = Standing{}
		}
	}
	return settle(home, r)
}

// write changes the record under its lock.
func write(home string, change func(Standing) (Standing, error)) (Standing, error) {
	var out Standing
	err := protected.New(home).Update(ns, standingName, func(raw string, ok bool) (string, bool, error) {
		var r Standing
		if ok && json.Unmarshal([]byte(raw), &r) != nil {
			r = Standing{}
		}
		next, err := change(settle(home, r))
		if err != nil {
			return "", false, err
		}
		b, err := json.Marshal(next)
		if err != nil {
			return "", false, err
		}
		out = next
		return string(b), true, nil
	})
	return out, err
}

// Step takes home through event and answers where it stands after it; ErrNoStep when its state has no step for it.
func Step(home string, event Event, with With) (Standing, error) {
	out, err := write(home, func(r Standing) (Standing, error) {
		to, ok := StepOf(r.State, event)
		if !ok {
			return r, fmt.Errorf("%w: %s at %s", ErrNoStep, event, r.State)
		}
		next := Standing{State: to, At: time.Now().Unix(), SetAside: r.SetAside, Untold: r.Untold}
		switch event {
		case HandoverAsked:
			next.Node, next.Untold = with.Node, nil
		case Stopped, Copied, NoWord, Restarted:
			next.Node, next.Why = r.Node, r.Why
			if event == Restarted && r.State == Checking {
				next.At = r.At // its wait goes on
			}
		case Failed:
			next.Why = with.Why
			if r.State == TakingOver {
				next.Untold = &Failure{At: next.At, Why: with.Why}
			}
		case TookOver, NewerFound:
			next.Join = with.Join
			if with.SetAside != nil {
				next.SetAside = with.SetAside
			}
		case TakeOver:
			next.Untold = nil
		case Restored:
			next.Lead = with.Lead
		case Started:
			if r.Lead != nil {
				next.Promotion = &r.Lead.Promotion
			}
		}
		return next, nil
	})
	if err == nil {
		holdForTest(home, event)
	}
	return out, err
}

// Finish does what a step wrote and has not done: makes home a runner of the main computer it is to join, or the main computer it
// restored the copy to be. It can be run again after a stop in its middle.
func Finish(home string) error {
	r := StandingOf(home)
	switch {
	case r.Join != nil:
		if err := become(home, *r.Join); err != nil {
			return err
		}
		_, err := write(home, func(r Standing) (Standing, error) { r.Join = nil; return r, nil })
		return err
	case r.State == TakingOver && r.Lead != nil:
		if err := lead(home, r.Lead.Master); err != nil {
			return err
		}
		_, err := Step(home, Started, With{})
		return err
	}
	return nil
}

// Resume brings home's standing on after a start, before the daemon picks how it runs: what a step wrote is finished, and a move cut
// off goes on to the state a restart leads to.
func Resume(home string) error {
	if err := Finish(home); err != nil {
		return err
	}
	r := StandingOf(home)
	if !inFlight(r.State) {
		return nil
	}
	_, runner := Of(home)
	var err error
	switch {
	case r.State == TakingOver && runner:
		_, err = Step(home, Failed, With{Why: "Handline restarted before the take over finished"})
	case r.State == TakingOver || runner: // the credential says how it ended
		_, err = write(home, func(r Standing) (Standing, error) { return Standing{SetAside: r.SetAside, Untold: r.Untold}, nil })
	default:
		_, err = Step(home, Restarted, With{})
	}
	return err
}

// Told drops the failure of time at once the main computer has it.
func Told(home string, at int64) error {
	_, err := write(home, func(r Standing) (Standing, error) {
		if r.Untold != nil && r.Untold.At == at {
			r.Untold = nil
		}
		return r, nil
	})
	return err
}

// The files an older build kept these in: read until no home holds one.
func legacyPromotion(home string) string { return filepath.Join(home, "promoted.json") }
func legacySetAside(home string) string  { return filepath.Join(home, "set-aside.json") }

// PromotionOf is the promotion home's board has yet to take; false when none.
func PromotionOf(home string) (Promotion, bool) {
	if r := StandingOf(home); r.Promotion != nil {
		return *r.Promotion, true
	}
	var p Promotion
	return p, readJSON(legacyPromotion(home), &p)
}

// Promoted notes that the board has taken it.
func Promoted(home string) error {
	if err := os.Remove(legacyPromotion(home)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err := write(home, func(r Standing) (Standing, error) { r.Promotion = nil; return r, nil })
	return err
}

// SetAsideOf is the note of the board home set aside when a newer main computer outranked it; false when it set none aside so.
func SetAsideOf(home string) (SetAside, bool) {
	if r := StandingOf(home); r.SetAside != nil {
		return *r.SetAside, true
	}
	var s SetAside
	return s, readJSON(legacySetAside(home), &s)
}

func readJSON(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(b, v) == nil
}

// HoldFile is where a test's daemon reads the event to stop at: it writes HoldFile+".held" and goes on once the file is gone.
func HoldFile(home string) string { return filepath.Join(home, "hold-standing") }

// holdForTest stops the process after event's step for a test that names it, only under a test root, so a kill lands in that state.
func holdForTest(home string, event Event) {
	if root, _ := paths.Getenv("TEST_ROOT"); root == "" {
		return
	}
	held := HoldFile(home) + ".held"
	for {
		b, err := os.ReadFile(HoldFile(home))
		if err != nil || Event(b) != event {
			os.Remove(held)
			return
		}
		if os.WriteFile(held, b, 0o600) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
