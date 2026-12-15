package prompts

import (
	"context"
	"errors"

	"github.com/handline/handline/go/data/promptrows"
	"github.com/handline/handline/go/internal/hooks"
)

// callState is whether the call a prompt was raised for still waits on it, as the row's answerable column keeps it.
type callState int

const (
	callOver  callState = iota // the agent's own dialog shows in its terminal: answered there only
	callWaits                  // an answer given in the app reaches the call
)

// outlives is whether the wait on hook question id that ended on ctx ended because its hour ran out, so the agent's own dialog shows
// now: this call's, or the hook's own, which ends first when a daemon that came back took the question over.
func (e *Env) outlives(ctx context.Context, id int64) bool {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return true
	}
	b, err := e.get(id)
	return err == nil && b != nil && e.now().Unix()-b.FirstSeen >= HookWaitS
}

// callOver keeps agent's open question id standing once the call that waited on it is over, answerable in its terminal only; false when
// it was answered or closed first. The sweep settles it (settle), by this daemon or the next.
func (e *Env) callOver(id int64, agent string) bool {
	now, kept := e.now().Unix(), false
	e.hooks.endWait(id, func() { kept, _ = e.touch(id, now, nil, callOver) })
	if !kept {
		return false
	}
	e.graceStarts(agent, now) // its dialog has StaleS to come up
	e.changed(agent)
	return true
}

// settle is what becomes of r, an open question no call waits on. It has StaleS from this daemon's start, the Chat reader's return or its
// hour's end to be taken back or for its dialog to come up. After that a hook's question stands, answerable in the terminal only, while
// its agent waits at its dialog (AtDialog), and any other closes. ask, the question asking now ("" for none), takes the place at once of
// another question of its own call and of one that only the terminal answers: one question is open at a time.
func (e *Env) settle(r promptrows.Ask, ask string, now int64) error {
	over := e.graceOver(r.Agent, now)
	replaced := ask != "" && (r.Ask == ask || !r.Answerable)
	if !over && !replaced && r.Answerable {
		return nil
	}
	stands := !replaced && (!over || r.Source == HookSource && e.AtDialog != nil && e.AtDialog(r.Agent))
	label := Withdrawn
	if !r.Answerable && !replaced {
		label = hooks.AnsweredInTerminal
	}
	var err error
	e.hooks.unlessWaited(r.ID, func() {
		if stands {
			_, err = e.touch(r.ID, now, nil, callOver)
		} else {
			err = e.closeRow(r.ID, now, label)
		}
	})
	if err == nil && (!stands || r.Answerable) {
		e.changed(r.Agent)
	}
	return err
}
