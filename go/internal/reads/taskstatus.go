package reads

import (
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/actor"
)

// statusOf is the spec's Task.status: its state on the board, and for an open task the cause waitingOf found.
func (e *Env) statusOf(t row, state string, waiting map[string]any, since int64, b *board) (status.Status, error) {
	owner := t.str("owner")
	at := func(st, reason, text string, since int64) status.Status {
		return status.Status{State: st, Reason: reason, Text: text, Since: since}
	}
	switch state {
	case "done":
		return at(status.Done, status.Done, "done", t.i("done_at")), nil
	case "discarded":
		return at(status.Done, status.Discarded, "discarded: "+t.str("discard_reason"), t.i("discarded_at")), nil
	case "draft":
		if founder, err := b.personIsOwner(e); err != nil {
			return status.Status{}, err
		} else if founder { // only the founder runs it, so only their read says it waits on them
			held, since, err := e.heldOn(t.i("id"), b)
			if err != nil {
				return status.Status{}, err
			}
			if len(held) > 0 {
				return at(status.Waiting, status.You, "waits for you to run it: "+taskList(held)+waitVerb(len(held)), since), nil
			}
		}
		return at(status.Waiting, status.Opener, "draft: "+t.str("opened_by")+" has not queued it", t.i("created_at")), nil
	}
	name := b.agentName(e, owner)
	if on, _ := waiting["on"].(string); on != "task" && on != "founder" && actor.KindOf(owner) == actor.Agent {
		if why := b.agentAway(e, owner); why != "" { // nothing it does gets on until its machine can run it
			if since == 0 {
				since = t.i("created_at")
			}
			return at(status.Waiting, status.Paused, name+" waits: "+why, since), nil
		}
	}
	if waiting == nil {
		switch {
		case owner == db.Gate && t.str("watch_label") == "": // a lease's gate
			return at(status.Running, status.Watch, t.str("title"), t.i("sent_at")), nil
		case owner == db.Gate:
			text := "watching " + t.str("watch_label")
			switch why := t.str("watch_error"); {
			case strings.HasPrefix(why, db.PassHeld): // no failed read: it passed, and the close it makes waits
				text += " - " + why
			case why != "":
				text += " - last read failed: " + why
			}
			return at(status.Running, status.Watch, text, t.i("sent_at")), nil
		case actor.IsPerson(owner): // held by them, asking them nothing: a todo of their own
			return at(status.Running, status.Turn, "yours to do", t.i("created_at")), nil
		case state == "queued":
			return at(status.Preparing, status.Work, name+" gets it at the next tick", t.i("created_at")), nil
		}
		return at(status.Running, status.Turn, name+" has it", t.i("delivered_at")), nil
	}
	text, _ := waiting["text"].(string)
	switch waiting["on"] {
	case "task":
		s := at(status.Waiting, status.Task, text, since)
		s.Tasks, _ = waiting["tasks"].([]int64)
		return s, nil
	case "founder":
		return at(status.Waiting, status.You, text, since), nil
	case "full":
		return at(status.Stopped, status.Full, text, since), nil
	case "wall":
		s := at(status.Stopped, status.Wall, text, since)
		if e.Delivery != nil {
			row, err := db.GetAgentState(e.DB, owner)
			if err != nil {
				return s, err
			}
			if w, err := e.Delivery.Wall(e.DB, owner, row); err != nil {
				return s, err
			} else if w != nil {
				s.Until = w.Clock
			}
		}
		return s, nil
	}
	if text == states.Ready {
		return at(status.Preparing, status.Work, name+" gets it at the next tick", since), nil
	}
	return at(status.Waiting, status.Owner, text, since), nil
}

// waitVerb is " waits on it" after one task, " wait on it" after several.
func waitVerb(n int) string {
	if n == 1 {
		return " waits on it"
	}
	return " wait on it"
}
