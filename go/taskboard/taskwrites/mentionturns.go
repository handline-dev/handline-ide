package taskwrites

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// namedPeople is each other person a person's comment names (@handle) who is on the board and has no turn on the task yet: the comment
// asks them, so each gets a turn (mentionTurns). Only a person's comment is read so: an agent's names people as news, and it asks with a
// turn. The person whose question the writer answers is not asked back, and a comment that hands a turn or the task, or one on a task
// that is ended, Ready for its person or waiting on a run proposal, asks no one; nor one whose writer may not move its turns (said).
func (e *commentRun) namedPeople(tx *sql.Tx) (named []string, said string, err error) {
	if e.to != "" || e.owner != "" {
		return nil, "", nil
	}
	t, err := getTask(tx, e.tid)
	if err != nil || openRefusal(t, e.tid) != "" {
		return nil, "", err
	}
	turns, err := db.Turns(tx, e.tid)
	if err != nil {
		return nil, "", err
	}
	asker := ""
	if len(turns) > 0 {
		asker = turns[len(turns)-1].By
	}
	for _, k := range addr.Refs(e.body) {
		if !actor.IsPerson(k) || k == e.me || k == asker {
			continue
		}
		var refused *rpc.Error
		if err := turnPerson(tx, k); errors.As(err, &refused) {
			continue
		} else if err != nil {
			return nil, "", err
		}
		if in, err := db.InStack(tx, e.tid, k); err != nil {
			return nil, "", err
		} else if !in {
			named = append(named, k)
		}
	}
	if len(named) == 0 {
		return nil, "", nil
	}
	ready, err := readyNow(tx, e.tid)
	if err != nil {
		return nil, "", err
	}
	why, err := turnRefusal(tx, e.home, t, e.tid, e.me)
	switch {
	case err != nil:
		return nil, "", err
	case ready:
		why = fmt.Sprintf("T%d is Ready for %s: their Approve or Send back comes first", e.tid, addr.Ref(t.Acting))
	case topRunWaits(e.home, turns):
		why = fmt.Sprintf("T%d waits on a run proposal's Allow or Deny", e.tid)
	case len(turns)+len(named) > db.MaxTurns:
		why = fmt.Sprintf("T%d would carry more than %d turns", e.tid, db.MaxTurns)
	}
	if why != "" {
		return nil, fmt.Sprintf("; no one named gets a turn: %s", why), nil
	}
	return named, "", nil
}

// mentionTurns puts a turn on the task for each person the comment names (named), as an agent's turn to a person does, the comment its
// ask: each a turn of its own, never a rewrite of the question on top.
func (e *commentRun) mentionTurns(tx *sql.Tx) (string, error) {
	var said string
	for _, k := range e.named {
		h, asked, err := pushTurnOn(tx, e.home, e.tell, e.tid, e.me, k, e.body, e.added, "", "", "", stackAlone)
		if err != nil {
			return "", err
		}
		e.mentioned = append(e.mentioned, h)
		said += ", and " + asked.Msg
	}
	return said, nil
}
