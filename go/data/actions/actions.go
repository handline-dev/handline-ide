// Package actions keeps the outcome of each long action as one record: a move now, an update, a login or a start later. It is the only
// writer of the actions table. A kind runs once at a time for a subject, and a resend of the same request answers the row it began.
package actions

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// States of an action.
const (
	Running   = "running"
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

// Kinds of action; a subject is what the action is about, and the list a screen reads gives its last one.
const (
	KindMove            = "move"              // a workspace's move to another machine; subject the workspace's key
	KindTaskMove        = "task_move"         // a task's move to another machine; subject the task's number
	KindAgentDeviceMove = "agent_device_move" // an agent's move to another machine without a task; subject the agent's key
	KindAgentStart      = "agent_start"       // a new agent's first start; subject the agent's key
	KindContinueChat    = "continue_chat"     // an agent taking over a person's own chat; subject the agent's key
	KindLogin           = "login"             // an account's login; subject the account's name
	KindGitHub          = "github"            // a person's GitHub connection; subject the person's key
	KindUpdate          = "update"            // a machine's node id
	KindCLIUpdate       = "cli_update"        // a vendor's CLI on a machine, updated from Handline; subject <node>:<vendor>
	KindMakeMain        = "make_main"         // the node id of the machine that takes over
	KindPair            = "pair"              // a pairing's id, as device.pair answers it
	KindSettingSwitch   = "setting_switch"    // a model or effort switch that did not happen; subject the agent's key
)

// Row is one action.
type Row struct {
	ID            int64
	Kind, Subject string
	RequestID     string
	State, Stage  string
	Said          string
	Facts         map[string]any
	Progress      *Progress // nil when the action cannot count, or has not yet
	Cancellable   bool      // a cancel now would undo it
	StartedAt     int64
	StageAt       int64 // when Stage began
	EndedAt       int64 // 0 while it runs
	DismissedAt   int64 // 0 while it is shown
}

// Progress is how far a running action has come: Done of Of, in the unit of its stage.
type Progress struct{ Done, Of int64 }

// VisibleToHolder keeps a failed task move with the agent it was made for.
func (a Row) VisibleToHolder(holder string) bool {
	return a.State != Failed || a.Facts["agent"] == holder
}

// Listed is the action as a list gives its subject's last one: what it is, how it stands, how far it has come and whether it can be
// cancelled while it runs and, once it ended, what is said of it.
func (a Row) Listed() map[string]any {
	out := map[string]any{"id": a.ID, "kind": a.Kind, "state": a.State, "stage": a.Stage, "said": a.Said, "started_at": a.StartedAt,
		"cancellable": a.State == Running && a.Cancellable}
	if a.Kind == KindTaskMove || a.Kind == KindAgentDeviceMove {
		if target, ok := a.Facts["to"].(string); ok && target != "" {
			out["target"] = target
		}
	}
	if a.State == Running && a.Progress != nil {
		out["progress"] = map[string]any{"done": a.Progress.Done, "of": a.Progress.Of}
	}
	if a.EndedAt != 0 {
		out["ended_at"] = a.EndedAt
	}
	return out
}

// ErrRunning is returned by Begin when the kind already runs for the subject; the row answered with it is the one running.
var ErrRunning = errors.New("the action is running already")

const columns = "id, kind, subject, request_id, state, stage, said, facts, started_at, stage_at, COALESCE(ended_at, 0), COALESCE(dismissed_at, 0), progress_done, progress_of, cancellable"

func scan(r interface{ Scan(...any) error }) (Row, error) {
	var a Row
	var facts string
	var done, of sql.NullInt64
	if err := r.Scan(&a.ID, &a.Kind, &a.Subject, &a.RequestID, &a.State, &a.Stage, &a.Said, &facts, &a.StartedAt, &a.StageAt, &a.EndedAt, &a.DismissedAt, &done, &of, &a.Cancellable); err != nil {
		return a, err
	}
	if done.Valid && of.Valid {
		a.Progress = &Progress{Done: done.Int64, Of: of.Int64}
	}
	_ = json.Unmarshal([]byte(facts), &a.Facts)
	return a, nil
}

// Option is a way an action begins other than the default.
type Option func(*began)

type began struct{ cancellable bool }

// Cancellable begins the action as one a cancel can undo, until the kind says it can no longer (SetCancellable); with no option it
// begins as one that cannot be cancelled.
func Cancellable() Option { return func(b *began) { b.cancellable = true } }

// Begin starts an action of kind for subject at stage with its facts. A resend of requestID (not "") answers the row it began, created
// false; a kind already running for the subject answers that row with ErrRunning.
func Begin(q db.Q, kind, subject, requestID, stage string, facts map[string]any, now int64, opts ...Option) (row Row, created bool, err error) {
	var how began
	for _, o := range opts {
		o(&how)
	}
	if requestID != "" {
		row, err = scan(q.QueryRow("SELECT "+columns+" FROM actions WHERE kind = ? AND request_id = ?", kind, requestID))
		if err == nil {
			return row, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return row, false, err
		}
	}
	row, err = scan(q.QueryRow("SELECT "+columns+" FROM actions WHERE kind = ? AND subject = ? AND state = 'running'", kind, subject))
	if err == nil {
		return row, false, ErrRunning
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return row, false, err
	}
	b, _ := json.Marshal(nonNil(facts))
	res, err := q.Exec("INSERT INTO actions(kind, subject, request_id, state, stage, facts, started_at, stage_at, cancellable) VALUES(?, ?, ?, 'running', ?, ?, ?, ?, ?)",
		kind, subject, requestID, stage, string(b), now, now, how.cancellable)
	if err != nil {
		return row, false, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return row, false, err
	}
	row, err = Get(q, id)
	return row, true, err
}

func nonNil(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// Get is action id; sql.ErrNoRows when there is none.
func Get(q db.Q, id int64) (Row, error) {
	return scan(q.QueryRow("SELECT "+columns+" FROM actions WHERE id = ?", id))
}

// Stage records the stage a running action has reached, and when; its counts start over, so it has no progress until Count says it.
func Stage(q db.Q, id int64, stage string, now int64) error {
	_, err := q.Exec("UPDATE actions SET stage = ?, stage_at = ?, progress_done = NULL, progress_of = NULL WHERE id = ? AND state = 'running'", stage, now, id)
	return err
}

// Advance moves a running action from stage `from` to `to`, only while it is at `from`; false when it is not. Two callers that each
// advance or end an action from the same stage settle here: one wins.
func Advance(q db.Q, id int64, from, to string, now int64) (bool, error) {
	res, err := q.Exec("UPDATE actions SET stage = ?, stage_at = ?, cancellable = cancellable AND ? != 'copying' AND ? != 'stopping', progress_done = NULL, progress_of = NULL WHERE id = ? AND state = 'running' AND stage = ?", to, now, to, to, id, from)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Starting records that a running action has placed its work and waits for the new session, saying what the person reads meanwhile.
func Starting(q db.Q, id int64, said string, now int64) error {
	_, err := q.Exec("UPDATE actions SET stage = 'starting', stage_at = ?, said = ?, cancellable = 0, progress_done = NULL, progress_of = NULL WHERE id = ? AND state = 'running'", now, said, id)
	return err
}

// EndWhile closes a running action as state, only while it is at stage; false when it is not (it moved on, or ended).
func EndWhile(q db.Q, id int64, stage, state, said string, now int64) (bool, error) {
	res, err := q.Exec("UPDATE actions SET state = ?, said = ?, ended_at = ?, cancellable = 0, progress_done = NULL, progress_of = NULL WHERE id = ? AND state = 'running' AND stage = ?", state, said, now, id, stage)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Count records how far a running action has come in its stage: done of of, which must be known (of above 0); done is held within it.
func Count(q db.Q, id, done, of int64) error {
	if of <= 0 {
		return nil
	}
	done = min(max(done, 0), of)
	_, err := q.Exec("UPDATE actions SET progress_done = ?, progress_of = ? WHERE id = ? AND state = 'running'", done, of, id)
	return err
}

// Whether a cancel of a running action would undo it, as SetCancellable takes it.
const (
	CanCancel    = true
	CannotCancel = false
)

// SetCancellable records whether a cancel of a running action would undo it now: false once it is past the point of no return.
func SetCancellable(q db.Q, id int64, cancellable bool) error {
	_, err := q.Exec("UPDATE actions SET cancellable = ? WHERE id = ? AND state = 'running'", cancellable, id)
	return err
}

// SetFacts replaces action id's facts.
func SetFacts(q db.Q, id int64, facts map[string]any) error {
	b, _ := json.Marshal(nonNil(facts))
	_, err := q.Exec("UPDATE actions SET facts = ? WHERE id = ?", string(b), id)
	return err
}

// MarkWhile sets the fact key of a running action to true, only while it is at stage; false when it is not.
func MarkWhile(q db.Q, id int64, stage, key string) (bool, error) {
	res, err := q.Exec("UPDATE actions SET facts = json_set(facts, '$.'||?, json('true')) WHERE id = ? AND state = 'running' AND stage = ?", key, id, stage)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// End closes action id as state (Done, Failed or Cancelled) with what is said of it, as the person reads it. A closed action stays as it
// ended: only a running one is closed here.
func End(q db.Q, id int64, state, said string, now int64) (ended bool, err error) {
	res, err := q.Exec("UPDATE actions SET state = ?, said = ?, ended_at = ?, cancellable = 0, progress_done = NULL, progress_of = NULL WHERE id = ? AND state = 'running'", state, said, now, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Dismiss hides a finished action from the screen that shows its subject.
func Dismiss(q db.Q, id, now int64) error {
	_, err := q.Exec("UPDATE actions SET dismissed_at = ? WHERE id = ? AND state != 'running'", now, id)
	return err
}

// DismissFailures hides earlier failed attempts for a subject when a new attempt begins.
func DismissFailures(q db.Q, kind, subject string, now int64) error {
	_, err := q.Exec("UPDATE actions SET dismissed_at = ? WHERE kind = ? AND subject = ? AND state = 'failed' AND dismissed_at IS NULL", now, kind, subject)
	return err
}

// ByRequest is the action a write with requestID began, found false when none did.
func ByRequest(q db.Q, kind, requestID string) (Row, bool, error) {
	return one(q.QueryRow("SELECT "+columns+" FROM actions WHERE kind = ? AND request_id = ?", kind, requestID))
}

// RunningOf is the action of kind that runs for subject, found false when none does.
func RunningOf(q db.Q, kind, subject string) (Row, bool, error) {
	return one(q.QueryRow("SELECT "+columns+" FROM actions WHERE kind = ? AND subject = ? AND state = 'running'", kind, subject))
}

// one is the row a lookup found, found false when it matched none.
func one(r interface{ Scan(...any) error }) (Row, bool, error) {
	row, err := scan(r)
	if errors.Is(err, sql.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

// Of are the actions of kind, oldest first, in one of states (all when none is given).
func Of(q db.Q, kind string, states ...string) ([]Row, error) {
	rs, err := q.Query("SELECT "+columns+" FROM actions WHERE kind = ? ORDER BY id", kind)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []Row
	for rs.Next() {
		a, err := scan(rs)
		if err != nil {
			return nil, err
		}
		if len(states) == 0 || contains(states, a.State) {
			out = append(out, a)
		}
	}
	return out, rs.Err()
}

// Last is the newest action of kind for subject that is not dismissed: what its screen shows until the next Begin or a Dismiss.
func Last(q db.Q, kind, subject string) (Row, bool, error) {
	return maybe(scan(q.QueryRow("SELECT "+columns+" FROM actions WHERE kind = ? AND subject = ? AND dismissed_at IS NULL ORDER BY id DESC LIMIT 1", kind, subject)))
}

// TaskMoveForClaim is the move that closed a task's claim: a completed one, or one placed and waiting for the new session to start.
func TaskMoveForClaim(q db.Q, task, claim int64) (Row, bool, error) {
	return maybe(scan(q.QueryRow("SELECT "+columns+" FROM actions WHERE kind = ? AND subject = ? AND (state = 'done' OR state = 'running' AND stage = 'starting') AND json_extract(facts, '$.claim') = ? ORDER BY id DESC LIMIT 1", KindTaskMove, "t"+strconv.FormatInt(task, 10), claim)))
}

// maybe is a scanned row as an answer that may be none: no row is not an error.
func maybe(row Row, err error) (Row, bool, error) {
	if errors.Is(err, sql.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

// RunningFor is the action of kind running for subject; false when none runs.
func RunningFor(q db.Q, kind, subject string) (Row, bool, error) {
	return maybe(scan(q.QueryRow("SELECT "+columns+" FROM actions WHERE kind = ? AND subject = ? AND state = 'running'", kind, subject)))
}

// LastOf is the newest action for subject of any of kinds that is not dismissed: for a subject whose screen shows the latest of several
// kinds, as an agent's does of its start and of a takeover of a chat.
func LastOf(q db.Q, subject string, kinds ...string) (Row, bool, error) {
	var best Row
	var found bool
	for _, kind := range kinds {
		row, ok, err := Last(q, kind, subject)
		if err != nil {
			return best, false, err
		}
		if ok && (!found || row.ID > best.ID) {
			best, found = row, true
		}
	}
	return best, found, nil
}

// LastFor returns the latest visible action of kind for each subject in one read.
func LastFor(q db.Q, kind string, subjects []string) (map[string]Row, error) {
	out := make(map[string]Row, len(subjects))
	if len(subjects) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(subjects)+1)
	args = append(args, kind)
	for _, subject := range subjects {
		args = append(args, subject)
	}
	rows, err := q.Query(string("SELECT "+sqltext.SQL(columns)+" FROM actions WHERE id IN (SELECT MAX(id) FROM actions WHERE kind = ? AND subject IN ("+sqltext.Marks(len(subjects))+") AND dismissed_at IS NULL GROUP BY subject)"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		row, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out[row.Subject] = row
	}
	return out, rows.Err()
}

// FailRunning ends every action still running, but those of the kinds that carry on across a restart, as failed with what Handline
// says of it; for the daemon to call as it starts, when no action can be running.
func FailRunning(q db.Q, now int64, except ...string) error {
	todo, err := running(q)
	if err != nil {
		return err
	}
	for _, p := range todo {
		if contains(except, p.kind) {
			continue
		}
		said := "Handline restarted during " + strings.ReplaceAll(p.kind, "_", " ") + "."
		if p.kind == KindTaskMove || p.kind == KindAgentDeviceMove {
			said = "Handline restarted during the move"
		}
		if _, err := End(q, p.id, Failed, said, now); err != nil {
			return err
		}
	}
	return nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

type pending struct {
	id   int64
	kind string
}

// running are the actions in the running state, read whole before any is changed.
func running(q db.Q) ([]pending, error) {
	rows, err := q.Query("SELECT id, kind FROM actions WHERE state = 'running'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.kind); err != nil {
			return nil, err
		}
		todo = append(todo, p)
	}
	return todo, rows.Err()
}
