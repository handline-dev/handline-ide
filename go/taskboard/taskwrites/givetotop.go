package taskwrites

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// givesToTop is whether by's handoff of task t to `to` gives it to the agent on its one turn, which t's owner or a person put there: a
// turn meant as a handoff. A deeper stack, a person's turn or one whose pass runs something keeps the refusal.
func givesToTop(tx *sql.Tx, t *task, by, to string) (bool, error) {
	if to != t.Acting || to == t.Owner || actor.IsPerson(to) || by != t.Owner && !actor.IsPerson(by) || t.done() || t.DiscardedBy.String != "" {
		return false, nil
	}
	turns, err := db.Turns(tx, t.ID)
	if err != nil || len(turns) != 1 {
		return false, err
	}
	u := turns[0]
	return u.OnPass == "" && (u.By == t.Owner || actor.IsPerson(u.By)), nil
}

// giveToTop moves no delivery to the front, and its say is a plain one, not a notice.
const (
	notTypedNow = false
	notNotice   = false
)

// notSystem is handOff's system for an agent's own handoff, which its team's edges are checked for; asSystem for the daemon's own.
const (
	notSystem = false
	asSystem  = true
)

// giveToTop makes task t its top turn's agent's own: the turn goes and the owner waits on nothing. The agent already acts on it, so its
// delivery is a say, not a task that stops what it does.
func giveToTop(tx *sql.Tx, tell Teller, t *task, by, told string, more ...kv) (Handover, *Asked, error) {
	h := Handover{Task: t.ID, By: by, From: t.Owner, To: t.Acting, Title: t.Title}
	err := shiftTask(tx, tell, &h, "handed to "+h.To, notTypedNow, func() error {
		if _, err := db.ClearTurns(tx, t.ID, by, ""); err != nil {
			return err
		}
		if err := db.EditTask(tx, t.ID, by, db.TaskEdit{Owner: &h.To}); err != nil {
			return err
		}
		return addEvent(tx, by, "task_handoff", append([]kv{{"task_id", t.ID}, {"from", h.From}, {"to", h.To}, {"note", told},
			{"at", float64(time.Now().UnixNano()) / 1e9}}, more...)...)
	})
	if err != nil {
		return h, nil, err
	}
	say := fmt.Sprintf("T%d handed to you by %s: %s\n\nIt is yours now, no longer a turn: there is nothing to pass back to %s.", t.ID, addr.Ref(by),
		t.Title, addr.Ref(h.From))
	if told != "" {
		say += "\n\n" + told
	}
	if h.RID, err = addSay(tx, h.To, say, notNotice); err != nil {
		return h, nil, err
	}
	return h, &Asked{OK: true, Msg: fmt.Sprintf("it already acts on T%d, which is its own now", t.ID)}, nil
}
