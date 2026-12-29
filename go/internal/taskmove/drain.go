package taskmove

import (
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/internal/outcome"
)

// ErrStray means a local session is still running outside its closed terminal.
var ErrStray = errors.New("a second session is still running outside its terminal; end it, then move again")

// Drainer holds one agent while its old session closes and its last commit is copied.
type Drainer struct {
	Hold        func(Plan) bool
	Unhold      func(Plan)
	Picking     func(string) bool
	Alive       func(string) bool
	Idle        func(string) bool
	Gone        func(Plan) (bool, error)
	Close       func(string) (bool, string)
	BeforeClose func(Plan) error
	LetGo       func(string) (bool, string)
	Fence       func(string) (func(), error)
	Wait        time.Duration
	Poll        time.Duration
}

// Drain keeps the hold and fence until the caller releases them after its transaction.
func (d Drainer) Drain(plan Plan, copyWork func(bool) error) (func(), error) {
	if !d.Hold(plan) {
		return nil, fmt.Errorf("the task or its workspace is moving already")
	}
	var unfence func()
	release := func() {
		if unfence != nil {
			unfence()
		}
		d.Unhold(plan)
	}
	hadSession := false
	if !plan.SourceOffline {
		var err error
		hadSession, err = d.closeSource(plan)
		if err != nil {
			return release, err
		}
	}
	if err := copyWork(hadSession); err != nil {
		return release, err
	}
	if !plan.SourceOffline {
		if ok, said := d.LetGo(plan.Agent); !ok {
			return release, fmt.Errorf("the agent could not let go: %s", said)
		}
	}
	var err error
	unfence, err = d.Fence(plan.Agent)
	return release, err
}

func (d Drainer) closeSource(plan Plan) (bool, error) {
	wait, poll := d.Wait, d.Poll
	if wait == 0 {
		wait = outcome.Limit
	}
	if poll == 0 {
		poll = time.Second
	}
	deadline := time.Now().Add(wait)
	for d.Picking(plan.Agent) || d.Alive(plan.Agent) && !d.Idle(plan.Agent) {
		if !time.Now().Before(deadline) {
			return false, fmt.Errorf("the agent is still working; move it again when it finishes")
		}
		time.Sleep(poll)
	}
	hadSession := d.Alive(plan.Agent)
	if hadSession && d.BeforeClose != nil {
		if err := d.BeforeClose(plan); err != nil {
			return false, err
		}
	}
	if hadSession {
		if ok, said := d.Close(plan.Agent); !ok {
			return false, fmt.Errorf("the agent could not close: %s", said)
		}
	}
	gone, err := d.Gone(plan)
	if err != nil {
		return false, err
	}
	if !gone {
		return false, ErrStray
	}
	return hadSession, nil
}
