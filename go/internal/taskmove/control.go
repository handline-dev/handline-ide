package taskmove

import (
	"errors"
	"strconv"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// stop moves action id from waiting for the turn to stopping it, and keeps the call that presses Esc for the drain. Only a move still
// waiting can be told Now; a Cancel that came first has ended it.
func (m *Mover) stop(q db.Q, id int64, interrupt func(string) error) error {
	moved, err := actions.Advance(q, id, "wait", "stopping", m.now())
	if err != nil {
		return err
	}
	if !moved {
		return rpc.Refused("The move is past waiting for the turn.", "state", "")
	}
	if interrupt != nil {
		m.live.Store(id, interrupt)
	}
	return nil
}

// runningMove is the move of a task, or of an agent when task is 0, that is under way.
func (m *Mover) runningMove(q db.Q, task int64, agent string) (actions.Row, error) {
	if task != 0 {
		row, found, err := actions.RunningFor(q, actions.KindTaskMove, "t"+strconv.FormatInt(task, 10))
		if err != nil {
			return row, err
		}
		if !found {
			return row, rpc.Refused("The task has no move under way.", "state", "")
		}
		return row, nil
	}
	var found actions.Row
	for _, kind := range []string{actions.KindTaskMove, actions.KindAgentDeviceMove} {
		rows, err := actions.Of(q, kind, actions.Running)
		if err != nil {
			return actions.Row{}, err
		}
		for _, row := range rows {
			if holderOf(row) != agent {
				continue
			}
			if found.ID == 0 || movable(row) && !movable(found) {
				found = row // a move still at its wait is the one Move now and Cancel mean
			}
		}
	}
	if found.ID == 0 {
		return found, rpc.Refused("The agent has no device move under way.", "state", "")
	}
	return found, nil
}

// ownMove is the running move person may say Now or Cancel of: their own, or any when they are an owner.
func (m *Mover) ownMove(q db.Q, task int64, agent, person string, owner bool) (actions.Row, error) {
	row, err := m.runningMove(q, task, agent)
	if err == nil && !owner && row.Facts["person"] != person {
		return row, rpc.Refused("Only the person who began the move, or an owner, can change it.", "role", "")
	}
	return row, err
}

// MoveNow tells the move of a task (or of an agent when task is 0) that waits for a turn to stop that turn and go on with the handoff.
func (m *Mover) MoveNow(q db.Q, task int64, agent, person string, owner bool, interrupt func(string) error) error {
	row, err := m.ownMove(q, task, agent, person, owner)
	if err != nil {
		return err
	}
	return m.stop(q, row.ID, interrupt)
}

// Cancel ends the move of a task (or of an agent when task is 0) while it still waits for the turn; once stopping began it is refused.
func (m *Mover) Cancel(q db.Q, task int64, agent, person string, owner bool) error {
	row, err := m.ownMove(q, task, agent, person, owner)
	if err != nil {
		return err
	}
	return m.cancelled(q, row)
}

// CancelRow ends action row, as action.cancel names it, while it still waits for the turn: for the person who began it or an owner.
func (m *Mover) CancelRow(q db.Q, named actions.Row, person string, owner bool) error {
	row, err := actions.Get(q, named.ID)
	if err != nil {
		return err
	}
	if !owner && row.Facts["person"] != person {
		return rpc.Refused("Only the person who began the move, or an owner, can change it.", "role", "")
	}
	return m.cancelled(q, row)
}

// cancelled ends row cancelled if it is at its wait, else refuses.
func (m *Mover) cancelled(q db.Q, row actions.Row) error {
	ended, err := actions.EndWhile(q, row.ID, "wait", actions.Cancelled, "The move was cancelled.", m.now())
	if err != nil {
		return err
	}
	if !ended {
		return rpc.Refused("The move is past waiting for the turn: it can no longer be cancelled.", "state", "")
	}
	return nil
}

// Control is what was said of the move carried by plan's action, for the drain that waits for the turn.
func (m *Mover) Control(plan Plan) Control {
	if m == nil {
		return Control{}
	}
	row, err := actions.Get(m.DB, plan.Action)
	if err != nil {
		return Control{}
	}
	if row.State == actions.Cancelled {
		return Control{Cancelled: true}
	}
	_, stopped := m.stoppedTurns.Load(plan.Action)
	c := Control{Now: row.State == actions.Running && (row.Stage == "stopping" || row.Stage == "handoff" || row.Stage == "copying" && stopped)}
	if v, ok := m.live.Load(plan.Action); ok {
		c.Interrupt, _ = v.(func(string) error)
	}
	return c
}

// Staged records the stage the move has reached.
func (m *Mover) Staged(plan Plan, stage string) {
	if m == nil {
		return
	}
	_, _ = actions.Advance(m.DB, plan.Action, "stopping", stage, m.now())
}

// NoNote records that the agent's handoff note did not arrive in time: the new session is told.
func (m *Mover) NoNote(plan Plan) {
	if m != nil {
		m.noNote.Store(plan.Action, true)
	}
}

// missedNote is whether the move went on without the agent's handoff note.
func (m *Mover) missedNote(id int64) bool {
	_, ok := m.noNote.LoadAndDelete(id)
	return ok
}

// HandedOff and NotHandedOff say, for Passed, whether the stop and the handoff Move now asks for are done (or need no doing).
const (
	HandedOff    = true
	NotHandedOff = false
)

// Passed moves the move to copying, from whichever stage it waited at; ErrCancelled when Cancel ended it first, ErrNowLate when Move now came
// after the wait looked and its stop and handoff are yet to be done (handedOff false), and an error when it ended for another reason. After
// it a Cancel and a Move now are refused.
func (m *Mover) Passed(plan Plan, handedOff bool) error {
	if m == nil {
		return nil
	}
	from := []string{"wait"}
	if handedOff {
		from = append(from, "stopping", "handoff")
	}
	for _, stage := range from {
		if moved, err := actions.Advance(m.DB, plan.Action, stage, "copying", m.now()); err != nil {
			return err
		} else if moved {
			if stage != "wait" {
				m.stoppedTurns.Store(plan.Action, true)
			}
			return nil
		}
	}
	row, err := actions.Get(m.DB, plan.Action)
	switch {
	case err != nil:
		return err
	case row.State == actions.Cancelled:
		return ErrCancelled
	case row.State != actions.Running:
		return errors.New("the task move is no longer running")
	case row.Stage == "stopping" || row.Stage == "handoff":
		return ErrNowLate
	}
	return nil // already at copying
}

// movable is whether a move is still at a stage Move now or Cancel reach.
func movable(row actions.Row) bool {
	return row.Stage == "wait" || row.Stage == "stopping" || row.Stage == "handoff"
}

// holderOf is the agent a move is about now: the holder a replan gave it, else the agent the request named.
func holderOf(row actions.Row) string {
	if holder, _ := row.Facts["holder"].(string); holder != "" {
		return holder
	}
	agent, _ := row.Facts["agent"].(string)
	return agent
}
