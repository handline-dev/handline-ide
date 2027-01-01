package taskmove

import (
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/internal/outcome"
)

// longWait is how long a turn under way is waited for when nothing should cut it short.
const longWait = 24 * time.Hour

// ErrStray means a local session is still running outside its closed terminal.
var ErrStray = failure(SaidNotEnded, errors.New("a second session is still running outside its terminal; end it, then move again"))

// Drainer holds one agent while its old session closes and its last commit is copied.
type Drainer struct {
	Hold         func(Plan) bool
	Unhold       func(Plan)
	Picking      func(string) bool
	TakeTerminal func(string) (func(), bool)
	Alive        func(string) bool
	Idle         func(string) bool
	Gone         func(Plan) (bool, error)
	Close        func(string) error
	BeforeClose  func(Plan) error
	LetGo        func(string) (bool, string)
	Fence        func(string) (func(), error)
	Stopped      func() bool     // the daemon is stopping: a turn is waited for no longer
	Lost         func(Plan) bool // the source went offline while its turn was waited for
	// Control is what the person has said of the move since it began: Cancel (it ended), or Now with the call that presses Esc on a turn.
	Control func(Plan) Control
	// Note asks the agent, at its prompt, for its handoff note, once, and is whether the move waits for it (handoff Env.Hold, kind move).
	Note func(string) bool
	// Staged is told the stage the move has reached while it waits for the turn: stopping becomes handoff once the turn is stopped.
	Staged func(Plan, string)
	// Passed is told the wait for the turn is over and the session is to be closed: false when the move was cancelled meanwhile, after
	// which it can no longer be.
	Passed func(plan Plan, handedOff bool) error
	// NoNote is told the handoff note did not arrive in time and the move went on without it.
	NoNote func(Plan)
	Wait   time.Duration
	Poll   time.Duration
	// Pause is how long a turn is left after Esc before Esc is pressed again; HandoffWait how long the note is waited for.
	Pause, HandoffWait time.Duration
}

// Control is a person's word on a move that waits: Cancelled once it ended, Now once Move now was said, Interrupt the way to stop the turn.
type Control struct {
	Cancelled, Now bool
	Interrupt      func(agent string) error
}

// ErrNowLate is Passed finding Move now said after the wait for the turn looked: the wait goes on with it.
var ErrNowLate = errors.New("move now was said after the wait looked")

// ErrCancelled is a drain that found its move cancelled.
var ErrCancelled = errors.New("the move was cancelled")

const (
	// handoffWait is how long a Move now waits for the agent's handoff note before the move goes on without it.
	handoffWait = 5 * time.Minute
	// interruptPause is how long a stopped turn is left before Esc is pressed on it again.
	interruptPause = 3 * time.Second
)

// Drain keeps the hold and fence until the caller releases them after its transaction.
func (d Drainer) Drain(plan Plan, copyWork func() error) (func(), error) {
	if !d.Hold(plan) {
		const moving = "the task or its workspace is moving already"
		return nil, failure(moving, errors.New(moving))
	}
	var unfence func()
	var unlock func()
	release := func() {
		if unfence != nil {
			unfence()
		}
		if unlock != nil {
			unlock()
		}
		d.Unhold(plan)
	}
	var err error
	unlock, err = d.closeSource(plan)
	if err != nil {
		return release, err
	}
	if err := copyWork(); err != nil {
		return release, err
	}
	if !plan.SourceOffline {
		if ok, said := d.LetGo(plan.Agent); !ok {
			return release, failure(SaidNotEnded, fmt.Errorf("the agent could not let go: %s", said))
		}
	}
	if unfence, err = d.Fence(plan.Agent); err != nil {
		err = failure(SaidWorking, err) // a write of its is still on the way
	}
	return release, err
}

func (d Drainer) closeSource(plan Plan) (func(), error) {
	wait, poll := d.Wait, d.Poll
	if wait == 0 {
		wait = outcome.Limit
	}
	if plan.LongWait {
		wait = longWait
	}
	if poll == 0 {
		poll = time.Second
	}
	deadline := time.Now().Add(wait)
	over := func() bool { return !time.Now().Before(deadline) || d.Stopped != nil && d.Stopped() }
	lost := func() bool { return d.Lost != nil && d.Lost(plan) }
	for {
		var note noteState
		if !plan.SourceOffline {
			if err := d.waitForTurn(plan, poll, over, lost, &note); err != nil {
				return nil, err
			}
		}
		if d.Passed == nil {
			break
		}
		// Past this point the move can no longer be cancelled or told Now. A Now said after the wait looked is not lost: the stop and the
		// handoff happen first.
		err := d.Passed(plan, plan.SourceOffline || note.done || !d.Alive(plan.Agent))
		if errors.Is(err, ErrNowLate) {
			continue
		}
		if err != nil {
			return nil, err
		}
		break
	}
	take := func() (func(), error) {
		for {
			if unlock, ok := d.TakeTerminal(plan.Agent); ok {
				return unlock, nil
			}
			if over() {
				return nil, failure("it is still starting", errors.New("the agent is starting; move it again in a moment"))
			}
			time.Sleep(poll)
		}
	}
	unlock, err := take()
	if err != nil {
		return nil, err
	}
	if plan.SourceOffline {
		return unlock, nil
	}
	for d.Picking(plan.Agent) || d.Alive(plan.Agent) && !d.Idle(plan.Agent) {
		unlock()
		if over() {
			return nil, stillWorking()
		}
		time.Sleep(poll)
		unlock, err = take()
		if err != nil {
			return nil, err
		}
	}
	hadSession := d.Alive(plan.Agent)
	if hadSession {
		unlock()
		unlock = nil
	}
	if hadSession && d.BeforeClose != nil {
		if err := d.BeforeClose(plan); err != nil {
			return nil, err
		}
	}
	if hadSession {
		if err := d.Close(plan.Agent); err != nil {
			return nil, fmt.Errorf("the agent could not close: %w", err)
		}
		unlock, err = take()
		if err != nil {
			return nil, err
		}
	}
	gone, err := d.Gone(plan)
	if err != nil {
		return unlock, err
	}
	if !gone {
		return unlock, ErrStray
	}
	return unlock, nil
}

func stillWorking() error {
	return failure(SaidWorking, errors.New("the agent is still working; move it again when it finishes"))
}

// waitForTurn waits until the agent is at its prompt. A move told Move now presses Esc on the turn, then asks for the handoff note and
// waits for it, at most handoffWait, however long that note takes to write.
func (d Drainer) waitForTurn(plan Plan, poll time.Duration, over, lost func() bool, note *noteState) error {
	pause, noteWait := d.Pause, d.HandoffWait
	if pause == 0 {
		pause = interruptPause
	}
	if noteWait == 0 {
		noteWait = handoffWait
	}
	var pressed time.Time
	for {
		if !note.asked.IsZero() && d.Stopped != nil && d.Stopped() {
			return errors.New("the daemon is stopping")
		}
		var c Control
		if d.Control != nil {
			c = d.Control(plan)
		}
		if c.Cancelled {
			return ErrCancelled
		}
		busy := d.Picking(plan.Agent) || d.Alive(plan.Agent) && !d.Idle(plan.Agent)
		stopping := c.Now && d.Alive(plan.Agent)
		// The turn that writes the note may never end: the ask is given up on once its wait is over, busy or not.
		if note.expired(noteWait) {
			d.giveUp(plan, note)
		}
		if stopping && !busy && d.noteWaits(plan, note, noteWait) {
			if d.Stopped != nil && d.Stopped() {
				return errors.New("the daemon is stopping")
			}
			time.Sleep(poll)
			continue
		}
		if !busy {
			note.done = stopping // Now was seen, and the stop and the handoff were done as it asks
			return nil
		}
		if lost() {
			const offline = "its device went offline"
			return failure(offline, errors.New(offline))
		}
		// The note's own wait is bounded by handoffWait, not by the deadline of the turn.
		if over() && (note.asked.IsZero() || note.gaveUp) {
			return stillWorking()
		}
		// A turn writing the note is left to end; any other is stopped.
		if stopping && (note.asked.IsZero() || note.gaveUp) && c.Interrupt != nil && time.Since(pressed) >= pause {
			pressed = time.Now()
			_ = c.Interrupt(plan.Agent)
		}
		time.Sleep(poll)
	}
}

// noteState is how far the ask for the handoff note has come: when it went out, and whether it was given up on.
type noteState struct {
	asked  time.Time
	gaveUp bool
	done   bool // the wait for the turn ended with Move now in force
}

// noteWaits asks for the handoff note once the agent is at its prompt and is whether the move goes on waiting for it, for at most wait.
func (d Drainer) noteWaits(plan Plan, n *noteState, wait time.Duration) bool {
	if n.gaveUp || d.Note == nil || !d.Note(plan.Agent) {
		return false
	}
	if n.asked.IsZero() {
		n.asked = time.Now()
		if d.Staged != nil {
			d.Staged(plan, "handoff")
		}
	}
	if n.expired(wait) {
		d.giveUp(plan, n)
	}
	return !n.gaveUp
}

// expired is whether the note was asked for more than wait ago and not given up on yet.
func (n noteState) expired(wait time.Duration) bool {
	return !n.asked.IsZero() && !n.gaveUp && time.Since(n.asked) >= wait
}

// giveUp ends the wait for the note: the move goes on without it and says so.
func (d Drainer) giveUp(plan Plan, n *noteState) {
	n.gaveUp = true
	if d.NoNote != nil {
		d.NoNote(plan)
	}
}
