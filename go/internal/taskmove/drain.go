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
var ErrStray = errors.New("a second session is still running outside its terminal; end it, then move again")

// Drainer holds one agent while its old session closes and its last commit is copied.
type Drainer struct {
	Hold         func(Plan) bool
	Unhold       func(Plan)
	Picking      func(string) bool
	TakeTerminal func(string) (func(), bool)
	Alive        func(string) bool
	Idle         func(string) bool
	Gone         func(Plan) (bool, error)
	Close        func(string) (bool, string)
	BeforeClose  func(Plan) error
	LetGo        func(string) (bool, string)
	Fence        func(string) (func(), error)
	Stopped      func() bool     // the daemon is stopping: a turn is waited for no longer
	Lost         func(Plan) bool // the source went offline while its turn was waited for
	Wait         time.Duration
	Poll         time.Duration
}

// Drain keeps the hold and fence until the caller releases them after its transaction.
func (d Drainer) Drain(plan Plan, copyWork func() error) (func(), error) {
	if !d.Hold(plan) {
		return nil, fmt.Errorf("the task or its workspace is moving already")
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
			return release, fmt.Errorf("the agent could not let go: %s", said)
		}
	}
	unfence, err = d.Fence(plan.Agent)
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
	for !plan.SourceOffline && (d.Picking(plan.Agent) || d.Alive(plan.Agent) && !d.Idle(plan.Agent)) {
		if lost() {
			return nil, errors.New("its device went offline")
		}
		if over() {
			return nil, fmt.Errorf("the agent is still working; move it again when it finishes")
		}
		time.Sleep(poll)
	}
	take := func() (func(), error) {
		for {
			if unlock, ok := d.TakeTerminal(plan.Agent); ok {
				return unlock, nil
			}
			if over() {
				return nil, fmt.Errorf("the agent is starting; move it again in a moment")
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
			return nil, fmt.Errorf("the agent is still working; move it again when it finishes")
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
		if ok, said := d.Close(plan.Agent); !ok {
			return nil, fmt.Errorf("the agent could not close: %s", said)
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
