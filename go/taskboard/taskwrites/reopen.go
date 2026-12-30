package taskwrites

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// reopenMethod is task.reopen: a done task sent back to doing by anyone, with a one-line reason its opener and
// assignee are told. A discarded task comes back as a draft: its requests were closed with it, so it is queued again to be sent.
func reopenMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		note := ""
		if v, ok := p["note"]; ok && v != nil {
			if note, ok = v.(string); !ok {
				return nil, rpc.BadParam("note is text", "note")
			}
		}
		by := c.Caller.Actor()
		var notes []told
		var freed []string
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			freed = nil
			msg, n, err := Reopen(tx, home, by, tid, note, &freed)
			if err != nil {
				return nil, err
			}
			notes = n
			return accepted(msg, nil), nil
		})
		if err == nil && tell != nil {
			tell.Notified(notes)
			if len(freed) > 0 {
				tell.Edited(Edited{Task: tid, By: by, Freed: freed})
			}
		}
		return out, err
	}
}

// Reopen sends done task tid back to doing, or a discarded one back as a draft, by `by` with a one-line note its opener and owner are
// told: what it says, and whom to tell (Teller.Notified) once tx commits.
func Reopen(tx *sql.Tx, home, by string, tid int64, note string, freed *[]string) (string, []told, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return "", nil, err
	}
	if t == nil {
		return "", nil, refusal(fmt.Sprintf("no task T%d", tid))
	}
	if err := refusePerson(tx, home, tid, by, "reopen"); err != nil {
		return "", nil, err
	}
	if t.Parent.Valid {
		if discarded, err := db.StoryDiscarded(tx, t.Parent.Int64); err != nil {
			return "", nil, err
		} else if discarded {
			return "", nil, refusal(fmt.Sprintf("task T%d is discarded: it cannot take new work", t.Parent.Int64))
		}
	}
	discarded := t.DiscardedBy.Valid && t.DiscardedBy.String != ""
	if !t.done() && !discarded {
		return "", nil, refusal(fmt.Sprintf("task T%d is not done - nothing to reopen", tid))
	}
	said := strings.TrimSpace(textsafe.Oneline(note))
	how := ""
	if discarded {
		how = " as a draft"
	}
	msg := fmt.Sprintf("task T%d reopened%s by %s", tid, how, addr.Ref(by))
	if said != "" {
		msg += ": " + said
	}
	if discarded {
		res, err := tx.Exec("UPDATE tasks SET discarded_by = NULL, discarded_at = NULL, discard_reason = NULL, queued_by = NULL "+
			"WHERE id = ? AND discarded_by IS NOT NULL", tid)
		if err != nil {
			return "", nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", nil, refusal(fmt.Sprintf("task T%d was reopened by someone else just now", tid))
		}
		msg += fmt.Sprintf(" - `hl task queue T%d` sends it again", tid)
		if err := addEvent(tx, by, "reopen_task", kv{"task_id", tid}, kv{"reason", said}, kv{"was", "discarded"}); err != nil {
			return "", nil, err
		}
		if err := reopenStoryState(tx, t, by, freed); err != nil {
			return "", nil, err
		}
		notes, err := tellTask(tx, home, by, msg, t.OpenedBy, t.Owner)
		return msg, notes, err
	}
	if err := refreshSent(tx, tid); err != nil { // done cleared it; a request still out on it sends it again
		return "", nil, err
	}
	res, err := tx.ExecContext(context.Background(), "UPDATE tasks SET done_evidence = NULL, done_at = NULL, timeout_at = NULL, timeout_left = NULL "+
		"WHERE id = ? AND done_evidence IS NOT NULL", tid)
	if err != nil {
		return "", nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", nil, refusal(fmt.Sprintf("task T%d was reopened by someone else just now", tid))
	}
	if err := db.SetTaskTodo(tx, tid, nil); err != nil { // the count was for the work that ended
		return "", nil, err
	}
	if doing, err := db.IsDoing(tx, tid); err != nil {
		return "", nil, err
	} else if doing { // a doing task's clock restarts from now
		if _, err := tx.Exec("UPDATE tasks SET timeout_at = ? + timeout_s WHERE id = ? AND timeout_s IS NOT NULL", time.Now().Unix(), tid); err != nil {
			return "", nil, err
		}
	}
	after, err := newestRequest(tx)
	if err != nil {
		return "", nil, err
	}
	if err := addEvent(tx, by, "reopen_task", kv{"task_id", tid}, kv{"reason", said}, kv{"after_request", after}); err != nil {
		return "", nil, err
	}
	if err := reopenStoryState(tx, t, by, freed); err != nil {
		return "", nil, err
	}
	notes, err := tellTask(tx, home, by, msg, t.OpenedBy, t.Owner)
	return msg, notes, err
}

func reopenStoryState(tx *sql.Tx, t *task, by string, freed *[]string) error {
	if err := (db.Story{Q: tx}).Reopen(t.ID); err != nil {
		return err
	}
	if t.Parent.Valid {
		if _, err := db.SyncStoryAncestors(tx, t.Parent.Int64, by); err != nil {
			return err
		}
		blocked, err := freeStoryHolders(tx, t.Parent.Int64)
		if err != nil {
			return err
		}
		if freed != nil {
			*freed = append(*freed, blocked...)
		}
	}
	return nil
}
