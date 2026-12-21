package proposalwrites

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
)

// RunTurner puts on and takes off the owner's turn that a run proposal on its agent's task is (taskwrites.RunTurns).
type RunTurner interface {
	Push(tx *sql.Tx, tid int64, by, pid, ask string) (after func(), pushed bool, err error)
	End(tx *sql.Tx, tid int64, pid, by, outcome, note, told string) (after func(), ended bool, err error)
}

// runTask is the task a run proposal was raised on, 0 for none or another kind.
func runTask(p *Prop) int64 {
	tid, _ := p.get("task").(int64)
	if p.kind() != "run" {
		return 0
	}
	return tid
}

// pushRunTurn puts the owner's turn on the task the agent raised run proposal p on: the proposal is that task's ask. One not put on (no
// Turns, no owner to decide it, a refusal) leaves the proposal its own ask, as it is logged.
func (e *Env) pushRunTurn(p *Prop, by string) {
	tid := runTask(p)
	if tid == 0 || e.Turns == nil {
		return
	}
	heldMu.Lock() // as a decision and a withdraw take it: one that came first leaves nothing to ask
	defer heldMu.Unlock()
	if now, err := e.load(p.id()); err != nil || now == nil || now.str("state") != "proposed" {
		return
	}
	command, _ := p.runCommand()
	ask := fmt.Sprintf("Run proposal %s: %s\n%s", p.id(), textsafe.Oneline(p.str("why")), command)
	if err := e.inTx(func(tx *sql.Tx) (func(), error) {
		after, _, err := e.Turns.Push(tx, tid, by, p.id(), ask)
		return after, err
	}); err != nil {
		e.logf("proposal %s: the owner's turn was not put on T%d, so the proposal is its own ask: %v", p.id(), tid, err)
	}
}

// runTurnOn is whether the top turn of run proposal p's task is p's.
func (e *Env) runTurnOn(p *Prop) bool {
	tid := runTask(p)
	if tid == 0 || e.Turns == nil {
		return false
	}
	turns, err := db.Turns(e.DB, tid)
	return err == nil && len(turns) > 0 && turns[len(turns)-1].OnPass == db.TurnOnPassRun && turns[len(turns)-1].Evidence == p.id()
}

// endRunTurn takes run proposal p's turn off its task, by `by` with outcome and note, and gives the task back to its agent with told.
// It answers whether the turn came off.
func (e *Env) endRunTurn(p *Prop, by, outcome, note, told string) bool {
	tid := runTask(p)
	if tid == 0 || e.Turns == nil {
		return false
	}
	ended := false
	err := e.inTx(func(tx *sql.Tx) (func(), error) {
		after, ok, err := e.Turns.End(tx, tid, p.id(), by, outcome, note, told)
		ended = ok
		return after, err
	})
	if err != nil {
		e.logf("proposal %s: its turn on T%d did not come off: %v", p.id(), tid, err)
		return false
	}
	return ended
}

// inTx runs fn in a transaction it commits, then what fn left for after the commit.
func (e *Env) inTx(fn func(tx *sql.Tx) (func(), error)) error {
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // after a commit it does nothing
	after, err := fn(tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if after != nil {
		after()
	}
	return nil
}

// runAnswered is what the agent of run proposal p is told as its task comes back to it once the owner `by` answered it.
func runAnswered(p *Prop, tid int64, by, call, note, said string) string {
	if call == "rejected" {
		text := fmt.Sprintf("T%d is your turn again: %s denied your run proposal %s", tid, addr.Ref(by), p.id())
		if note != "" {
			text += ": " + note
		}
		return text
	}
	return withApprovalNote(fmt.Sprintf("T%d is your turn again: %s allowed your run proposal %s (%s); its end comes to you", tid, addr.Ref(by), p.id(), said), note)
}
