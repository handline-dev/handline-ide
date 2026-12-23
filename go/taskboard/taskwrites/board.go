package taskwrites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/paths"
)

// The board's facts, read in the transaction of the write that needs them.

// task is the columns of a task row the writes read.
type task struct {
	ID                                  int64
	Owner, OpenedBy, Title              string
	Acting                              string // its top turn's agent, else Owner
	DoneEvidence, DiscardedBy, QueuedBy sql.NullString
	Reporter                            sql.NullString
	SentAt                              sql.NullInt64
	TimeoutS                            sql.NullInt64
	Parent                              sql.NullInt64
	PR                                  sql.NullInt64
	PRRepo                              string // the repository of PR as its host names it (owner/name), "" when only a number was given
}

func getTask(tx *sql.Tx, tid int64) (*task, error) {
	t := &task{ID: tid}
	err := tx.QueryRowContext(context.Background(), string("SELECT owner, opened_by, title, done_evidence, discarded_by, queued_by, sent_at, timeout_s, parent_task, reporter, "+
		"pr, COALESCE(pr_repo, ''), "+db.ActingSQL("tasks")+" FROM tasks WHERE id = ?"), tid).
		Scan(&t.Owner, &t.OpenedBy, &t.Title, &t.DoneEvidence, &t.DiscardedBy, &t.QueuedBy, &t.SentAt, &t.TimeoutS, &t.Parent, &t.Reporter,
			&t.PR, &t.PRRepo, &t.Acting)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

// openTask is the task, refused when there is none or it has ended.
func openTask(tx *sql.Tx, tid int64) (*task, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, refusal(fmt.Sprintf("no task T%d", tid))
	}
	if t.done() || t.DiscardedBy.String != "" {
		return nil, refusal(fmt.Sprintf("T%d has ended", tid))
	}
	return t, nil
}

func (t *task) done() bool { return t.DoneEvidence.Valid && t.DoneEvidence.String != "" }

// reporter is who the task answers to, its opener when none was set.
func (t *task) reporter() string {
	if t.Reporter.String != "" {
		return t.Reporter.String
	}
	return t.OpenedBy
}

// asker is who the task answers to when it closes: its reporter when one was set; else the person of the first request linked to it that
// a person sent, else whoever opened it.
func asker(tx *sql.Tx, t *task) (string, error) {
	if t.Reporter.String != "" {
		return t.Reporter.String, nil
	}
	var who string
	err := tx.QueryRowContext(context.Background(), string("SELECT r.requester FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND "+
		actor.PersonSQL("r.requester")+" ORDER BY l.rowid LIMIT 1"), t.ID).Scan(&who)
	if errors.Is(err, sql.ErrNoRows) {
		return t.OpenedBy, nil
	}
	return who, err
}

const eventTask = "CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END"

// state is db.TaskState in the write's transaction: discarded, done, doing, queued or draft.
func state(tx *sql.Tx, t *task) (string, error) {
	row, err := db.GetTask(tx, t.ID)
	if err != nil || row == nil {
		return "", err
	}
	return db.TaskState(tx, row)
}

// refreshSent sets tasks.sent_at (once) while a request that asks something is out on the task, and clears it when none is left.
func refreshSent(tx *sql.Tx, tid int64) error {
	_, err := tx.Exec("UPDATE tasks SET sent_at = CASE WHEN EXISTS "+
		"(SELECT 1 FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = tasks.id "+
		"AND (r.state = 'queued' OR (r.state = 'landed' AND r.kind = 'task' "+
		"AND r.target = tasks.owner AND r.queue_order IS NOT NULL))) THEN COALESCE(sent_at, ?) ELSE NULL END WHERE id = ?",
		time.Now().Unix(), tid)
	return err
}

func newestRequest(tx *sql.Tx) (int64, error) {
	var n int64
	err := tx.QueryRow("SELECT COALESCE(MAX(id), 0) FROM requests").Scan(&n)
	return n, err
}

// kv is one key and value of an event payload: the keys go out in the order given.
type kv struct {
	K string
	V any
}

// addEvent appends an event, its payload written in the order of `payload`.
func addEvent(tx *sql.Tx, agent, kind string, payload ...kv) error {
	p := make([]db.KV, len(payload))
	for i, e := range payload {
		p[i] = db.KV(e)
	}
	_, err := db.AddEvent(tx, agent, kind, p...)
	return err
}

// assignable is whether key may own or answer for a task: an agent of home, or a person on the board who was not removed.
func assignable(q db.Q, home, key string) (bool, error) {
	if !actor.IsPerson(key) {
		return contains(paths.ListAgents(home), key), nil
	}
	role, err := addr.PersonRole(q, key)
	return role != "", err
}

// personRefusal is why by, a person, may not act on task tid, or "": only the task's person (the person it answers to) or an owner acts
// on it; any other person reads it and comments. An agent is not refused here: its rules are the write's own.
func personRefusal(q db.Q, home string, tid int64, by, act string) (string, error) {
	if !actor.IsPerson(by) {
		return "", nil
	}
	if owners.Is(home, by) {
		return "", nil
	}
	if p, err := addr.TaskPerson(q, tid); err != nil || p == by {
		return "", err
	}
	return fmt.Sprintf("only the task's person or an owner can %s T%d", act, tid), nil
}

// confirmRefusal is why by, a person, may not confirm task tid, or "": a confirming act (Approve, Send back, Run, Pass, answering a
// person's turn) is any person's on the board, whoever the task answers to, and the act records who did it. An agent is not refused here.
func confirmRefusal(q db.Q, tid int64, by, act string) (string, error) {
	if !actor.IsPerson(by) {
		return "", nil
	}
	if role, err := addr.PersonRole(q, by); err != nil || role != "" {
		return "", err
	}
	return fmt.Sprintf("only a person on the board can %s T%d", act, tid), nil
}

// refusePerson is personRefusal as a write's refusal error, nil when by may act.
func refusePerson(q db.Q, home string, tid int64, by, act string) error {
	why, err := personRefusal(q, home, tid, by, act)
	if err != nil || why == "" {
		return err
	}
	return refusal(why)
}
