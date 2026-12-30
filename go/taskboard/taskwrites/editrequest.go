package taskwrites

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/jsontext"
)

func (e *editRun) changeRequest(tx *sql.Tx) (string, string, error) {
	before, err := db.TaskWaits(tx, e.tid)
	if err != nil {
		return "", "", err
	}
	why, msg, err := setRequest(tx, e.home, e.tid, e.me, e.serves)
	if err != nil || why != "" {
		return why, msg, err
	}
	parent, _, err := (db.Story{Q: tx}).ParentPart(e.tid)
	if err != nil {
		return "", "", err
	}
	if parent.Valid {
		freed, err := freeStoryHolders(tx, parent.Int64)
		if err != nil {
			return "", "", err
		}
		e.done.Freed = append(e.done.Freed, freed...)
	}
	if !before {
		return why, msg, nil
	}
	after, err := db.TaskWaits(tx, e.tid)
	if err != nil {
		return "", "", err
	}
	if !after {
		acting, err := db.Acting(tx, e.tid)
		if err != nil {
			return "", "", err
		}
		e.done.Freed = append(e.done.Freed, acting)
	}
	return why, msg, nil
}

// setRequest makes task tid serve the person's request of task serves, or none when serves is 0: by its opener or a person, on a task
// with no parent and no sub-task that no other task serves. A task that was a request of its own from a message stops being one.
func setRequest(tx *sql.Tx, home string, tid int64, by string, serves int64) (string, string, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return fmt.Sprintf("no task T%d", tid), "", err
	}
	if by != t.OpenedBy && !actor.IsPerson(by) {
		return fmt.Sprintf("T%d was opened by %s: only its opener, the task's person or an owner sets the request it serves", tid, addr.Ref(t.OpenedBy)), "", nil
	}
	if by != t.OpenedBy {
		if why, err := personRefusal(tx, home, tid, by, "set the request of"); err != nil || why != "" {
			return why, "", err
		}
	}
	if t.Parent.Valid {
		return fmt.Sprintf("T%d serves its parent T%d's request: move it to the top first (`hl task edit T%d --no-parent`)", tid, t.Parent.Int64, tid), "", nil
	}
	var old sql.NullInt64
	var others, children int
	if err := tx.QueryRow("SELECT request, (SELECT COUNT(*) FROM tasks o WHERE o.request = ?1 AND o.id != ?1), "+
		"(SELECT COUNT(*) FROM tasks c WHERE c.parent_task = ?1) FROM tasks WHERE id = ?1", tid).Scan(&old, &others, &children); err != nil {
		return "", "", err
	}
	if others > 0 && old.Int64 == tid {
		return fmt.Sprintf("T%d is an owner request other tasks serve: it keeps it", tid), "", nil
	}
	if children > 0 {
		return fmt.Sprintf("T%d has sub-tasks, which serve its request: set it on a task with none", tid), "", nil
	}
	var req sql.NullInt64
	if serves != 0 {
		if err := tx.QueryRow("SELECT request FROM tasks WHERE id = ?", serves).Scan(&req); err == sql.ErrNoRows {
			return fmt.Sprintf("there is no T%d", serves), "", nil
		} else if err != nil {
			return "", "", err
		}
		if !req.Valid {
			return fmt.Sprintf("T%d serves no owner request", serves), "", nil
		}
	}
	if old == req {
		return fmt.Sprintf("T%d already serves %s - nothing to edit", tid, requestWords(req)), "", nil
	}
	if _, err := tx.ExecContext(context.Background(), "UPDATE tasks SET request = ?, own_part = CASE WHEN request=id THEN NULL ELSE own_part END, from_request = CASE WHEN request=id AND opened_by NOT GLOB 'p[0-9]*' THEN NULL ELSE from_request END, edited_by = ?, edited_at = ? WHERE id = ?", req, by, db.Now(), tid); err != nil {
		return "", "", err
	}
	if req.Valid {
		why, err := placeRequestWork(tx, home, tid, req.Int64, by)
		if err != nil || why != "" {
			return why, "", err
		}
	}
	if err := addEvent(tx, by, "edit_task", kv{"task_id", tid}, kv{"request", jsontext.Pairs{{K: "old", V: nullable(old)}, {K: "new", V: nullable(req)}}}); err != nil {
		return "", "", err
	}
	return "", fmt.Sprintf("task T%d edited by %s: serves %s, not %s", tid, addr.Ref(by), requestWords(req), requestWords(old)), nil
}

func placeRequestWork(tx *sql.Tx, home string, tid, story int64, by string) (string, error) {
	part, err := (db.Story{Q: tx}).Part(story)
	if err != nil {
		return "", err
	}
	if !part.Valid {
		return "", nil
	}
	if _, why, err := parentFor(tx, tid, story); err != nil || why != "" {
		return why, err
	}
	if err := refusePerson(tx, home, story, by, "open a sub-task under"); err != nil {
		return "", err
	}
	if err := (db.Story{Q: tx}).SetParent(tid, story); err != nil {
		return "", err
	}
	if why, err := checkMovedStoryWaits(tx, tid, story, 0, by); err != nil || why != "" {
		return why, err
	}
	if _, err := db.SyncStoryAncestors(tx, story, by); err != nil {
		return "", err
	}
	return "", addEvent(tx, by, "edit_task", kv{"task_id", tid}, kv{"parent", jsontext.Pairs{{K: "old", V: ""}, {K: "new", V: fmt.Sprintf("T%d", story)}}})
}

func requestWords(req sql.NullInt64) string {
	if !req.Valid {
		return "no owner request"
	}
	return fmt.Sprintf("the owner's request T%d", req.Int64)
}

func nullable(n sql.NullInt64) any {
	if !n.Valid {
		return nil
	}
	return n.Int64
}
