package peoplewrites

import (
	"context"
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// invitee is the person a new invite is for, making their link. One an earlier invite got no link for is taken over, the newest
// first, so asking again does not leave a second row.
func (e *Env) invitee(tx *sql.Tx, role string, now int64) (int64, error) {
	failed, err := team.InState(tx, team.StateLinkFailed)
	if err != nil {
		return 0, err
	}
	for i := len(failed) - 1; i >= 0; i-- {
		if e.linkHeld(failed[i]) {
			continue
		}
		// An owner's proof goes before a takeover as a member is written, as setRole's does: a stop in between leaves none.
		if role != "owner" {
			if err := e.keepRole(actor.Key(actor.Person, failed[i]), role); err != nil {
				return 0, err
			}
		}
		return failed[i], team.Retake(tx, failed[i], role, now)
	}
	return team.InvitePerson(tx, role, now)
}

// newLink is person.new_link: the person keeps their row, key and role, and freshLink makes the link.
func (e *Env) newLink(c *rpc.Conn, p map[string]any) (any, error) {
	id, err := personParam(p)
	if err != nil {
		return nil, err
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if _, err := current(tx, id); err != nil {
			return nil, err
		}
		state, err := team.StateOf(tx, id)
		if err != nil {
			return nil, err
		}
		if !state.NeedsLink() {
			return nil, noNewLink(actor.Key(actor.Person, id), state)
		}
		return map[string]any{"accepted": true, "person": actor.Key(actor.Person, id)}, nil
	})
}

// freshLink adds a new link for res's person to res after the reply is kept. The row stays as it was until there is one, so a failure
// changes nothing. A retry after the link was made gives another, as person.invite does.
func (e *Env) freshLink(c *rpc.Conn, res map[string]any) error {
	key, _ := res["person"].(string)
	_, id, _ := actor.Parse(key)
	if !e.holdLink(id) {
		return linkBusy()
	}
	defer e.releaseLink(id)
	state, err := e.stateNow(id)
	if errors.Is(err, team.ErrNoPerson) {
		return rpc.NotFoundError("no such person: " + key)
	} else if err != nil {
		return err
	}
	// Only a retry finds the link made already: any other call that does lost to another change of this row.
	if !state.NeedsLink() && (state != team.StateInvited || res["replayed"] != true) {
		return noNewLink(key, state)
	}
	link, expires, err := e.makeLink(devices.PersonOf(c), key, id)
	if err != nil {
		return err
	}
	res["link"], res["expires_at"] = link, expires.UTC().Format("2006-01-02T15:04:05Z")
	return nil
}

// stateNow is person id's state once the board writes in flight are in: a transaction here waits for theirs, so one that did not see
// the hold has ended.
func (e *Env) stateNow(id int64) (team.JoinState, error) {
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }() // it only reads
	return team.StateOf(tx, id)
}

func noNewLink(key string, state team.JoinState) error {
	why := "has joined"
	switch state {
	case team.StateMakingLink:
		return linkBusy()
	case team.StateInvited:
		why = "has a link that still works"
	case team.StateAccepted:
		why = "has accepted their invite"
	case team.StateRemoving, team.StateRemoved:
		why = "was removed"
	}
	return rpc.Refused(addr.Ref(key)+" "+why+": a new link is for an invite that ran out or got no link", "invite", "")
}

func linkBusy() error {
	return rpc.Refused("their invite is being changed: try again in a moment", "invite", "")
}

// holdLink marks person id's new link as being made, which leaves the row as it was: a removal and a new invite pass it by
// (linkHeld, asked inside their transaction). False when it is marked already.
func (e *Env) holdLink(id int64) bool {
	e.linkMu.Lock()
	defer e.linkMu.Unlock()
	if e.linking[id] {
		return false
	}
	if e.linking == nil {
		e.linking = map[int64]bool{}
	}
	e.linking[id] = true
	return true
}

func (e *Env) releaseLink(id int64) {
	e.linkMu.Lock()
	defer e.linkMu.Unlock()
	delete(e.linking, id)
}

func (e *Env) linkHeld(id int64) bool {
	e.linkMu.Lock()
	defer e.linkMu.Unlock()
	return e.linking[id]
}
