package taskwrites

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/owners"
)

// RunTurns puts on and takes off the owner's turn that an agent's run proposal on the task it is doing is (db.TurnOnPassRun): the
// proposal is that task's one ask of the owner, and its answer ends the turn.
type RunTurns struct {
	Home string
	Tell Teller
}

// Push puts the task's deciding owner on task tid for run proposal pid, raised by agent `by` that acts on it, with ask as the turn's text.
// pushed is false, with nothing changed, when the decider is no owner (only an owner answers a proposal) or a person acts on the task
// already. after runs once tx commits.
func (r RunTurns) Push(tx *sql.Tx, tid int64, by, pid, ask string) (after func(), pushed bool, err error) {
	acting, err := db.Acting(tx, tid)
	if err != nil || acting != by {
		return nil, false, err
	}
	person, err := addr.Decider(tx, tid)
	if err != nil || !actor.IsPerson(person) || !owners.Is(r.Home, person) {
		return nil, false, err
	}
	h, asked, err := pushTurn(tx, r.Home, r.Tell, tid, by, person, ask, 0, db.TurnOnPassRun, pid)
	if err != nil {
		return nil, false, err
	}
	return func() {
		h.After = asked.After
		r.Tell.HandedOver(h)
	}, true, nil
}

// End takes run proposal pid's turn off task tid, by `by` (the owner who answered it, or the agent that withdrew it) with outcome, and tells
// the agent below told. ended is false, with nothing changed, when the task's top turn is not that proposal's. after runs once tx commits.
func (r RunTurns) End(tx *sql.Tx, tid int64, pid, by, outcome, note, told string) (after func(), ended bool, err error) {
	turns, err := db.Turns(tx, tid)
	if err != nil || len(turns) == 0 {
		return nil, false, err
	}
	if top := turns[len(turns)-1]; top.OnPass != db.TurnOnPassRun || top.Evidence != pid {
		for _, u := range turns[:len(turns)-1] { // under another turn: it just goes, and the one above answers to the turn below
			if u.OnPass == db.TurnOnPassRun && u.Evidence == pid {
				return nil, true, db.DropTurn(tx, tid, u.Agent, outcome, note)
			}
		}
		return nil, false, nil
	}
	p, err := popTurnTold(tx, r.Home, r.Tell, tid, by, outcome, note, 0, told)
	if err != nil {
		return nil, false, err
	}
	return func() { p.tell(r.Tell) }, p.Asked == nil || p.Asked.OK, nil
}

// proposalState is the state line of a proposal file.
var proposalState = regexp.MustCompile(`(?m)^state:\s*"?([a-z_]+)`)

// runWaits is whether turn u is a run proposal's turn whose proposal still waits for its answer (its file under home's proposals
// reads proposed, approved, applying, in_progress or interrupted). One whose proposal was settled, or cannot be read, is a plain person's turn, which comes off as any does.
func runWaits(home string, u db.Turn) bool {
	if u.OnPass != db.TurnOnPassRun || u.Evidence == "" || filepath.Base(u.Evidence) != u.Evidence {
		return false
	}
	b, err := os.ReadFile(filepath.Join(home, "proposals", u.Evidence+".yaml"))
	if err != nil {
		return false
	}
	m := proposalState.FindSubmatch(b)
	return m != nil && slices.Contains([]string{"proposed", "approved", "applying", "in_progress", "interrupted"}, string(m[1]))
}

// topRunWaits is whether turns' top is a run proposal's turn that still waits (runWaits).
func topRunWaits(home string, turns []db.Turn) bool {
	return len(turns) > 0 && runWaits(home, turns[len(turns)-1])
}

// runTurnRefusal is why task tid's top turn may not be popped by hand, or "": a run proposal's turn ends with the proposal's answer.
func runTurnRefusal(q db.Q, home string, tid int64) (string, error) {
	turns, err := db.Turns(q, tid)
	if err != nil || !topRunWaits(home, turns) {
		return "", err
	}
	top := turns[len(turns)-1]
	return fmt.Sprintf("T%d waits on run proposal %s: its Allow or Deny answers it, or %s withdraws it", tid, top.Evidence, addr.Ref(top.By)), nil
}

// ownRunRefusal is why `by` may not ask a person on task tid while its own run proposal's turn is on top, or "": that proposal already
// asks them, and its answer comes back to by.
func ownRunRefusal(home string, turns []db.Turn, tid int64, by string) string {
	if !topRunWaits(home, turns) || turns[len(turns)-1].By != by {
		return ""
	}
	top := turns[len(turns)-1]
	return fmt.Sprintf("your run proposal %s already asks %s on T%d; its answer comes to you", top.Evidence, addr.Ref(top.Agent), tid)
}
