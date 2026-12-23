package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// A comment given with a new assignee (task.comment.add owner) moves the task in its own transaction, so the comment, and the founder's
// turn it passes, reach the new assignee and never the one it leaves.

// ownerParam is the agent a comment gives its task to, "" for none. exclusive: the comment hands the task on itself (turn, done, later).
func ownerParam(p map[string]any, home string, exclusive bool) (string, error) {
	owner, err := optText(p, "owner")
	switch {
	case err != nil || owner == "":
		return "", err
	case exclusive:
		return "", rpc.BadParam("owner goes with no turn, done or later", "owner")
	case actor.IsPerson(owner):
		return "", rpc.BadParam("owner is an agent: a person is asked with turn", "owner")
	case !contains(paths.ListAgents(home), owner):
		return "", agentNotFound(owner)
	}
	return owner, nil
}

// teamRouted is a handover the team's edges route, not the daemon's own step.
const teamRouted = false

// endTurn ends the founder's turn on task tid with their comment mid: a pass, or a send-back of a turn holding a done or handoff. With a new
// assignee (owner) other than the agent below, the turn comes off for the assignment to deliver (passed); else the task goes back below.
func endTurn(tx *sql.Tx, home string, tell Teller, tid int64, by, body string, mid int64, owner string, turns []db.Turn) (bool, *Popped, error) {
	outcome := db.TurnPass
	if top := turns[len(turns)-1]; top.OnPass == db.TurnOnPassFinish || top.OnPass == db.TurnOnPassHandoff {
		outcome = db.TurnSendBack
	}
	if passed, err := passTo(tx, tid, by, outcome, body, mid, owner, turns); err != nil || passed {
		return passed, nil, err
	}
	p, err := popTurn(tx, home, tell, tid, by, outcome, body, mid)
	if err != nil {
		return false, nil, err
	}
	return false, &p, nil
}

// passTo takes the founder's turn off task tid for their comment mid, without the return to the one below, when the comment gives the task
// to someone else (owner): answers whether it did, the assignment then delivering the task.
func passTo(tx *sql.Tx, tid int64, by, outcome, body string, mid int64, owner string, turns []db.Turn) (bool, error) {
	if owner == "" {
		return false, nil
	}
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return false, err
	}
	base, err := stackBase(tx, t)
	if err != nil || base != t.Owner { // a draft's opener asked: the answer goes back to it, and the draft takes a plain new assignee
		return false, err
	}
	to, err := taskSeat(tx, owner, tid)
	if err != nil || to == Below(turns, base) {
		return false, err
	}
	top, _, _, err := db.PopTurn(tx, tid, by, outcome, body, 0, mid)
	if err != nil {
		return false, err
	}
	if top.OnPass == db.TurnOnPassFinish || top.OnPass == db.TurnOnPassHandoff { // its later steps end with it
		if err := db.AnswerLater(tx, tid, top.Agent, 0); err != nil {
			return false, err
		}
	}
	return true, nil
}

// assigned is a comment's move of its task, and what it leaves for after the commit.
type assigned struct {
	passed bool // the comment took the founder's turn off (passTo): the task goes to the new assignee as a handover
	moved  *Handover
	asked  *Asked
	edited *Edited
	notes  []told
	said   string
}

// assign gives task tid to owner with comment mid (body), as task.edit owner does: with turns on it, or after passTo, as a handover whose
// delivery carries the comment; else as an edit, the task sent on after the commit. A refused move is the error.
func (a *assigned) assign(tx *sql.Tx, tell Teller, home string, tid int64, by, owner, body string, mid int64) error {
	t, err := getTask(tx, tid)
	if err != nil {
		return err
	}
	to, err := taskSeat(tx, owner, tid)
	if err != nil {
		return err
	}
	if top, err := givesToTop(tx, t, by, to); err != nil || to == t.Acting && !a.passed && !top {
		return err
	}
	turns, err := db.Turns(tx, tid)
	if err != nil {
		return err
	}
	if asked, err := draftAsked(tx, tid); err != nil {
		return err
	} else if asked { // a draft is delivered to no one: a new assignee is a plain edit
		if _, err := clearStack(tx, tid, by, ""); err != nil {
			return err
		}
		turns = nil
	}
	if to == t.Owner && len(turns) > 0 {
		return refusal(fmt.Sprintf("T%d is %s's already, and %s has a turn on it", tid, addr.Ref(to), addr.Ref(t.Acting)))
	}
	if a.passed || len(turns) > 0 {
		h, asked, err := handOffTold(tx, home, tell, tid, by, to, "", body, paths.ListAgents(home), teamRouted)
		if err != nil {
			return err
		}
		if !asked.OK {
			return refusal(asked.Msg)
		}
		if err := db.LinkCommentTell(tx, mid, h.To, h.RID); err != nil { // the delivery carries the comment: its tell
			return err
		}
		a.moved, a.asked = &h, asked
		a.said = fmt.Sprintf(", and T%d is %s's now", tid, addr.Ref(h.To))
		return nil
	}
	why, msg, err := editTask(tx, tid, by, home, &to, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		return err
	}
	if why != "" {
		return refusal(why)
	}
	if a.notes, err = tellTask(tx, home, by, msg, t.OpenedBy, t.Owner); err != nil {
		return err
	}
	a.edited = &Edited{Task: tid, By: by, WasOwner: t.Owner}
	a.said = "; " + msg
	return nil
}

// after is what a committed move leaves: the handover or the edit told. skip is the agent the move's delivery carries the comment to.
func (a *assigned) after(tell Teller) (skip []string, tail string) {
	switch {
	case a.moved != nil:
		a.moved.After = a.asked.After
		return []string{a.moved.To}, tell.HandedOver(*a.moved)
	case a.edited != nil:
		tell.Background("a comment's new assignee", func() {
			tell.Edited(*a.edited)
			tell.Notified(a.notes)
		})
	}
	return nil, ""
}
