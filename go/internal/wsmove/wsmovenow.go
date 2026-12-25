package wsmove

import (
	"slices"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// interruptPause is how long a turn is given to end after an Esc before it is pressed again: a second Esc soon after the first opens
// Claude Code's rewind menu, which keeps the session from ever being idle.
const interruptPause = 30 * time.Second

// MoveNow tells ws's move (its key or name), still waiting for its agents' turns, to stop the turns still running instead: letGo presses
// each one's Esc through interrupt (as session.interrupt does), has the agent write its handoff note, then closes it and lets it go.
// The ask is kept on the move's record, which letGo reads. Refused when ws is not moving; settled when the wait is over already (its agents
// were told to stop, or the move went on to copy the project).
func (m *Mover) MoveNow(ws string, interrupt func(agent string) error) error {
	w, err := m.workspaceOf(ws)
	if err != nil {
		return err
	}
	row, found, err := actions.RunningOf(m.DB, kind, actor.Key(actor.Workspace, w.ID))
	if err != nil {
		return err
	}
	if !found || !m.isLive(w.ID) {
		return rpc.Refused(w.Name+" is not moving.", "state", "")
	}
	switch row.Stage {
	case movestate.Wait:
	case movestate.Stop:
		return rpc.SettledRefusal(rpc.Settled{Outcome: "stopping the agents of " + w.Name, Same: true, At: row.StageAt})
	default:
		return rpc.SettledRefusal(rpc.Settled{Outcome: "past waiting for the agents of " + w.Name, At: row.StageAt})
	}
	m.liveMu.Lock()
	defer m.liveMu.Unlock()
	if _, live := m.live[w.ID]; !live {
		return rpc.Refused(w.Name+" is not moving.", "state", "")
	}
	// Written only while the row still waits, so it cannot undo what a later stage recorded of the move.
	if marked, err := actions.MarkWhile(m.DB, row.ID, movestate.Wait, "now"); err != nil {
		return err
	} else if !marked {
		return rpc.SettledRefusal(rpc.Settled{Outcome: "past waiting for the agents of " + w.Name, At: row.StageAt})
	}
	if m.interrupts == nil {
		m.interrupts = map[int64]func(string) error{}
	}
	m.interrupts[w.ID] = interrupt
	return nil
}

// nowAsked is whether the owner told ws's move to go on without waiting, as its record says.
func (m *Mover) nowAsked(ws int64) bool {
	id := m.recordOf(ws)
	if id == 0 {
		return false
	}
	row, err := actions.Get(m.DB, id)
	return err == nil && factsOf(row).Now
}

// stopping is what letGo has done to the agents of a move told Move now: whom it pressed Esc on and when, whom it asked for a
// handoff note (the turn that writes it must not be pressed on).
type stopping struct {
	tried   map[string]time.Time // when Esc was last pressed on each, to leave a turn its pause
	pressed map[string]time.Time // those it pressed Esc on: the turns it stopped
	asked   map[string]bool
}

func newStopping() *stopping {
	return &stopping{tried: map[string]time.Time{}, pressed: map[string]time.Time{}, asked: map[string]bool{}}
}

// stopTurn ends the turn agent has running, once an interruptPause; the turn that writes its handoff note is left to end.
func (m *Mover) stopTurn(w string, ws int64, a string, st *stopping) {
	m.liveMu.Lock()
	interrupt := m.interrupts[ws]
	m.liveMu.Unlock()
	if interrupt == nil || st.asked[a] || m.now().Sub(st.tried[a]) < interruptPause {
		return
	}
	st.tried[a] = m.now()
	if err := interrupt(a); err != nil {
		m.log("wsmove: %s: %s's turn not stopped: %v", w, a, err)
		return
	}
	st.pressed[a] = st.tried[a]
	m.log("wsmove: %s: %s's turn stopped for the move", w, a)
}

// closedForMove keeps agent, whose turn the move stopped and whose session it closed, to start again if the move ends short.
func (m *Mover) closedForMove(ws int64, a string) {
	m.liveMu.Lock()
	defer m.liveMu.Unlock()
	if m.stopped == nil {
		m.stopped = map[int64][]string{}
	}
	if !slices.Contains(m.stopped[ws], a) {
		m.stopped[ws] = append(m.stopped[ws], a)
	}
}

// noteDue is whether an agent whose turn letGo stopped is yet to write its handoff note: it is asked once it is at its prompt, and its
// session is closed once the note is in or the ask was left unanswered for as long as an ask is waited on.
func (m *Mover) noteDue(s Sessions, a string, st *stopping) bool {
	if s.Note == nil || !s.Note(a) {
		return false
	}
	st.asked[a] = true
	return true
}

// wakeStopped starts again, on the machine they ran on, the agents whose turns ws's move stopped, once the move ended short of its commit:
// their next session reads the note they wrote.
func (m *Mover) wakeStopped(ws int64, name string) {
	m.liveMu.Lock()
	agents := m.stopped[ws]
	delete(m.stopped, ws)
	delete(m.interrupts, ws)
	m.liveMu.Unlock()
	s, ok := m.Sessions()
	if !ok || s.Wake == nil {
		return
	}
	for _, a := range agents {
		if woken, said := s.Wake(a); !woken {
			m.log("wsmove: %s: %s not woken again: %s", name, a, said)
		}
	}
}

// forgetStopped drops what ws's move kept of the agents it stopped, once it committed.
func (m *Mover) forgetStopped(ws int64) {
	m.liveMu.Lock()
	delete(m.stopped, ws)
	delete(m.interrupts, ws)
	m.liveMu.Unlock()
}
