package wsmove

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// kind is the kind of action a move is.
const kind = "move"

// facts are what a move's action keeps of it besides its stage: the machines, what it made on the target (to take away if it ends
// before the machine is set) and what it left on the old machine (to remove once the project is somewhere else).
type facts struct {
	From         string   `json:"from"`
	To           string   `json:"to"`
	Made         []string `json:"made_on_target"`
	OldCopy      []string `json:"old_copy"`
	OldKeep      []string `json:"old_keep"`
	OldRemovedAt int64    `json:"old_removed_at,omitempty"`
	// Cleanup is set when a move ended with no mover and had made something on its target: the sweep takes Made away, as long as it is set.
	Cleanup bool `json:"cleanup_pending,omitempty"`
	// Now is set when the owner told the move to go on without waiting for its agents' turns (Move now): letGo reads it from the record.
	Now bool `json:"now,omitempty"`
}

func factsOf(row actions.Row) facts {
	var f facts
	b, _ := json.Marshal(row.Facts)
	_ = json.Unmarshal(b, &f)
	return f
}

func (f facts) asMap() map[string]any {
	f.Made, f.OldCopy, f.OldKeep = nonNil(f.Made), nonNil(f.OldCopy), nonNil(f.OldKeep)
	b, _ := json.Marshal(f)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// withMade is f with paths added to what the move made on its target.
func (f facts) withMade(paths []string) facts {
	for _, p := range paths {
		if !slices.Contains(f.Made, p) {
			f.Made = append(f.Made, p)
		}
	}
	return f
}

// begin starts ws's move from one machine to another in its first stage and records it; false when one is under way. The mover is
// marked live before the row exists, so a sweep never takes a move being begun for one that lost its mover.
func (m *Mover) begin(ws int64, from, to string, s start) (bool, error) {
	if !m.board().Begin(ws, to, m.now()) {
		return false, nil
	}
	m.liveMu.Lock()
	if m.live == nil {
		m.live = map[int64]int64{}
	}
	m.live[ws] = beginning
	m.liveMu.Unlock()
	row, created, err := actions.Begin(m.DB, kind, actor.Key(actor.Workspace, ws), s.requestID, movestate.Wait, facts{From: from, To: to}.asMap(), m.now().Unix(), actions.Cancellable())
	if err != nil || !created {
		m.liveMu.Lock()
		delete(m.live, ws)
		m.liveMu.Unlock()
		m.board().End(ws)
		if errors.Is(err, actions.ErrRunning) || err == nil {
			return false, nil // a move no process runs any more: the sweep ends it first
		}
		return false, err
	}
	m.liveMu.Lock()
	m.live[ws] = row.ID
	m.liveMu.Unlock()
	if s.began != nil {
		s.began(row)
	}
	return true, nil
}

// start is how a move was asked: the request it answers, and what to tell its asker once the move has a row.
type start struct {
	requestID string
	began     func(actions.Row)
}

// beginning marks a workspace whose move is being recorded.
const beginning = -1

func (m *Mover) end(ws int64) { m.board().End(ws) }

// recordOf is the id of the action of ws's move this process runs, 0 for none.
func (m *Mover) recordOf(ws int64) int64 {
	m.liveMu.Lock()
	defer m.liveMu.Unlock()
	return max(m.live[ws], 0)
}

// isLive is whether this process runs a move of ws.
func (m *Mover) isLive(ws int64) bool {
	m.liveMu.Lock()
	defer m.liveMu.Unlock()
	_, live := m.live[ws]
	return live
}

// closeRecord ends the action of ws's move that this process ran, if the move did not commit: it failed with why. The move has taken away
// what it made on its target as far as it could, so nothing is left for the sweep to remove: a path it could not remove stays to be
// seen, as a sweep that removed it later could take a project that arrived there since.
func (m *Mover) closeRecord(ws int64, why error) {
	m.liveMu.Lock()
	id := m.live[ws]
	delete(m.live, ws)
	delete(m.countedAt, ws)
	delete(m.interrupts, ws)
	m.liveMu.Unlock()
	if id <= 0 {
		return
	}
	state := actions.Failed
	if why != nil && m.board().Cancelled(ws) { // closeRecord runs before the board lets the move go
		state = actions.Cancelled
	}
	said := "The move stopped."
	if why != nil {
		said = why.Error()
		var refusal *rpc.Error
		if errors.As(why, &refusal) {
			said = refusal.Message
		}
	}
	row, err := actions.Get(m.DB, id)
	if err == nil {
		f := factsOf(row)
		f.Made, f.Cleanup = nil, false
		err = actions.SetFacts(m.DB, id, f.asMap())
	}
	if err == nil {
		_, err = actions.End(m.DB, id, state, said, m.now().Unix())
	}
	if err != nil {
		m.log("wsmove: a move's action not closed: %v", err)
	}
}

func (m *Mover) stage(ws int64, stage string) {
	m.board().Stage(ws, stage, m.now())
	m.liveMu.Lock()
	delete(m.countedAt, ws) // the stage's counts start over: its first one is recorded at once
	m.liveMu.Unlock()
	if id := m.recordOf(ws); id != 0 {
		if err := actions.Stage(m.DB, id, stage, m.now().Unix()); err != nil {
			m.log("wsmove: a move's stage not recorded: %v", err)
		}
	}
}

// count sets ws's counts in its stage on the board and the record.
func (m *Mover) count(ws, done, total int64) {
	m.board().Count(ws, done, total)
	m.record(ws, done, total)
}

// record puts how far ws's move has come on its record: the first count of a stage and the end of one at once, the others once a
// Spacing at most, as the board's generation moves; a count that cannot say its total yet is none.
func (m *Mover) record(ws, done, total int64) {
	id := m.recordOf(ws)
	if id == 0 || total <= 0 {
		return
	}
	now := m.now()
	m.liveMu.Lock()
	last, counted := m.countedAt[ws]
	if counted && done < total && now.Sub(last) < movestate.Spacing {
		m.liveMu.Unlock()
		return
	}
	if m.countedAt == nil {
		m.countedAt = map[int64]time.Time{}
	}
	m.countedAt[ws] = now
	m.liveMu.Unlock()
	if err := actions.Count(m.DB, id, done, total); err != nil {
		m.log("wsmove: a move's progress not recorded: %v", err)
	}
}

// leave is the board's Leave, the move's point of no return: once it holds, the record says a cancel can no longer undo the move.
func (m *Mover) leave(ws int64) bool {
	if !m.board().Leave(ws) {
		return false
	}
	if id := m.recordOf(ws); id != 0 {
		if err := actions.SetCancellable(m.DB, id, actions.CannotCancel); err != nil {
			m.log("wsmove: a move's record not marked past its cancel: %v", err)
		}
	}
	return true
}

// made records paths the move made on its target, before anything can fail that needs them gone.
func (m *Mover) made(ws int64, paths []string) {
	id := m.recordOf(ws)
	if id == 0 {
		return
	}
	row, err := actions.Get(m.DB, id)
	if err == nil {
		err = actions.SetFacts(m.DB, id, factsOf(row).withMade(paths).asMap())
	}
	if err != nil {
		m.log("wsmove: what a move made not recorded: %v", err)
	}
}

// commit sets workspace ws's machine to to and closes its action as done with the old copy to remove, as one.
func (m *Mover) commit(ws int64, to string, oldCopy, keep []string, said string) error {
	id := m.recordOf(ws)
	row, err := actions.Get(m.DB, id)
	if err != nil {
		return err
	}
	f := factsOf(row)
	f.OldCopy, f.OldKeep = oldCopy, keep
	tx, err := m.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // after Commit it does nothing
	if err := team.SetWorkspaceMachine(tx, ws, to); err != nil {
		return err
	}
	if err := actions.SetFacts(tx, id, f.asMap()); err != nil {
		return err
	}
	if err := actions.Stage(tx, id, "done", m.now().Unix()); err != nil {
		return err
	}
	if ended, err := actions.End(tx, id, actions.Done, said, m.now().Unix()); err != nil {
		return err
	} else if !ended {
		return errors.New("the move's record was ended by something else")
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	m.liveMu.Lock()
	delete(m.live, ws) // it is over: closing it as failed would be wrong
	delete(m.countedAt, ws)
	m.liveMu.Unlock()
	return nil
}
