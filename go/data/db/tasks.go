package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// OpenSQL is a task that is neither done nor discarded.
const OpenSQL = "done_evidence IS NULL AND discarded_by IS NULL"

// DefaultPriority is the priority a task is opened with.
const DefaultPriority = 2

// Task is one tasks row.
type Task struct {
	ID, CreatedAt, Priority                                int64
	Title, Owner, OpenedBy                                 string
	ParentTask, DoneAt, EditedAt, ClosedAt, DiscardedAt    sql.NullInt64
	MergedInto, QueuedAt, TimeoutS, TimeoutAt, DeliveredAt sql.NullInt64
	SentAt                                                 sql.NullInt64
	DoneEvidence, EditedBy, DiscardedBy                    sql.NullString
	DiscardReason, QueuedBy, Expects                       sql.NullString
	Reporter                                               sql.NullString
	Device, DeviceBy, RunAs                                sql.NullString
	Claim                                                  int64
	// Acting is who acts on the task now: its top turn's agent, else Owner (ActingSQL).
	Acting string
}

var taskCols = "id, title, owner, parent_task, opened_by, done_evidence, done_at, edited_by, edited_at, created_at, closed_at, " +
	"discarded_by, discard_reason, discarded_at, priority, merged_into, queued_by, queued_at, timeout_s, timeout_at, delivered_at, sent_at, expects, " +
	"reporter, device, device_by, run_as, claim, " + actingCol

// actingCol is ActingSQL for a query of the tasks table unaliased.
var actingCol = ActingSQL("tasks")

func (t *Task) dest() []any {
	return []any{&t.ID, &t.Title, &t.Owner, &t.ParentTask, &t.OpenedBy, &t.DoneEvidence, &t.DoneAt, &t.EditedBy, &t.EditedAt, &t.CreatedAt,
		&t.ClosedAt, &t.DiscardedBy, &t.DiscardReason, &t.DiscardedAt, &t.Priority, &t.MergedInto, &t.QueuedBy, &t.QueuedAt,
		&t.TimeoutS, &t.TimeoutAt, &t.DeliveredAt, &t.SentAt, &t.Expects, &t.Reporter, &t.Device, &t.DeviceBy, &t.RunAs, &t.Claim, &t.Acting}
}

// AnswersTo is who the task answers to: its reporter, or its opener when none was set.
func (t *Task) AnswersTo() string {
	if t.Reporter.String != "" {
		return t.Reporter.String
	}
	return t.OpenedBy
}

// Ended is whether the task is done or discarded.
func (t *Task) Ended() bool { return t.DoneEvidence.String != "" || t.DiscardedBy.String != "" }

func taskRows(q Q, query sqltext.SQL, args ...any) ([]*Task, error) {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Task
	for rows.Next() {
		t := &Task{}
		if err := rows.Scan(t.dest()...); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTask is the task with id tid, nil when there is no such task.
func GetTask(q Q, tid int64) (*Task, error) {
	ts, err := taskRows(q, "SELECT "+taskCols+" FROM tasks WHERE id = ?", tid)
	if err != nil || len(ts) == 0 {
		return nil, err
	}
	return ts[0], nil
}

// OpenTasks lists the tasks neither done nor discarded, by priority then id.
func OpenTasks(q Q) ([]*Task, error) {
	return taskRows(q, "SELECT "+taskCols+" FROM tasks WHERE "+OpenSQL+" ORDER BY priority, id")
}

// OpenTasksOf is the open tasks agent acts on (Task.Acting), by priority then id.
func OpenTasksOf(q Q, agent string) ([]*Task, error) {
	return taskRows(q, "SELECT "+taskCols+" FROM tasks WHERE "+actingCol+" = ? AND "+OpenSQL+" ORDER BY priority, id", agent)
}

// OpenChildTasks lists tid's open child tasks, by priority then id.
func OpenChildTasks(q Q, tid int64) ([]*Task, error) {
	return taskRows(q, "SELECT "+taskCols+" FROM tasks WHERE parent_task = ? AND "+OpenSQL+" ORDER BY priority, id", tid)
}

// TasksForRequest is the tasks a request is linked to, oldest first.
func TasksForRequest(q Q, rid int64) ([]*Task, error) {
	return taskRows(q, "SELECT "+taskCols+" FROM tasks WHERE id IN (SELECT task_id FROM task_requests WHERE request_id = ?) ORDER BY id", rid)
}

// TaskRequests is the requests linked to a task, as they are now.
func TaskRequests(q Q, tid int64) ([]*Request, error) {
	return requestRows(q, "SELECT r."+sqltext.ReplaceAll(requestCols, ", ", ", r.")+
		" FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? ORDER BY r.id", tid)
}

// HeldOtherTask is whether a task other than tid was ever delivered to agent: a task request to it, linked to that task, that reached it.
func HeldOtherTask(q Q, agent string, tid int64) (bool, error) {
	var held bool
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM requests r JOIN task_requests l ON l.request_id = r.id "+
		"WHERE r.target = ? AND r.kind = 'task' AND r.delivered_at IS NOT NULL AND l.task_id != ?)", agent, tid).Scan(&held)
	return held, err
}

// MoveRequester identifies whose routing applies when a delivery is moved.
func MoveRequester(requester, queuedBy, caller string) string {
	if requester == NoticeRequester {
		requester = queuedBy
		if requester == "" || requester == NoticeRequester {
			requester = caller
		}
	}
	return requester
}

// ReplaceSystemQueueRequester keeps a queued task's caller when a daemon delivery is moved.
func ReplaceSystemQueueRequester(q Q, tid int64, caller string) error {
	_, err := q.Exec("UPDATE tasks SET queued_by = ? WHERE id = ? AND queued_by = ?", caller, tid, NoticeRequester)
	return err
}

// LiveDelivery is the request that asks owner to do the task (the latest task delivery to that owner, queued or
// landed and not answered), nil when none.
func LiveDelivery(q Q, tid int64, owner string) (*Request, error) {
	rows, err := TaskRequests(q, tid)
	if err != nil {
		return nil, err
	}
	var last *Request
	for _, r := range rows {
		if r.Kind.String == "task" && r.Target == owner && (r.State == "queued" || r.State == Landed && r.QueueOrder.Valid) {
			last = r
		}
	}
	return last, nil
}

// HoldBlockedOriginal leaves an unbegun original delivery for placement after its blocker ends.
func HoldBlockedOriginal(q Q, tid int64) (*Request, error) {
	task, err := GetTask(q, tid)
	if err != nil || task == nil {
		return nil, err
	}
	if actor.IsPerson(task.Owner) || task.Owner == Gate || task.Acting != task.Owner || !task.QueuedBy.Valid || task.QueuedBy.String == task.Owner {
		return nil, nil
	}
	if begun, err := Begun(q, tid); err != nil || begun {
		return nil, err
	}
	turns, err := Turns(q, tid)
	if err != nil || len(turns) > 0 {
		return nil, err
	}
	delivery, err := blockedOriginalDelivery(q, task)
	if err != nil || delivery == nil {
		return nil, err
	}
	if delivery.State == "queued" {
		if _, err := CloseIfQueued(q, delivery.ID, "withdrawn", "waiting on a blocker"); err != nil {
			return nil, err
		}
	} else if err := EndHeld(q, tid, task.Owner); err != nil {
		return nil, err
	}
	if err := RefreshSent(q, tid); err != nil {
		return nil, err
	}
	if delivery.DeliveredAt.Valid || delivery.TypedAt.Valid || delivery.LandedAt.Valid || delivery.ReadAt.Valid {
		return delivery, nil
	}
	return nil, nil
}

func blockedOriginalDelivery(q Q, task *Task) (*Request, error) {
	var original sql.NullInt64
	err := q.QueryRow("SELECT json_extract(payload, '$.request_id') FROM events WHERE kind = 'task_new' AND json_valid(payload) AND json_extract(payload, '$.task_id') = ? ORDER BY id LIMIT 1", task.ID).Scan(&original)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil || !original.Valid {
		return nil, err
	}
	requests, err := TaskRequests(q, task.ID)
	if err != nil {
		return nil, err
	}
	for _, request := range requests {
		if request.ID != original.Int64 && request.Kind.String != "say" && Asks(request) {
			return nil, nil
		}
	}
	delivery, err := LiveDelivery(q, task.ID, task.Owner)
	if err != nil || delivery == nil || delivery.ID != original.Int64 {
		return nil, err
	}
	return delivery, nil
}

// BlockingSQL includes discarded blockers until the dependent removes them.
func BlockingSQL(alias sqltext.SQL) sqltext.SQL {
	return "(" + alias + ".done_evidence IS NULL OR " + alias + ".discarded_by IS NOT NULL)"
}

// TaskBlockers is the unfinished or discarded tasks still blocking tid.
func TaskBlockers(q Q, tid int64) ([]*Task, error) {
	return taskRows(q, "SELECT "+taskCols+" FROM tasks WHERE id IN (SELECT blocks_on FROM task_blocks WHERE task_id = ?) AND "+BlockingSQL("tasks")+" ORDER BY id", tid)
}

// NewTask opens a task and records the request it serves (SetTaskRequest). The clock of timeoutS starts when the task is doing, so timeout_at stays NULL. A reporter of "" is the opener.
func NewTask(q Q, title, owner, openedBy string, parent int64, priority int64, expects string, timeoutS int64, reporter string) (int64, error) {
	return NewTaskServing(q, title, owner, openedBy, parent, priority, expects, timeoutS, reporter, sql.NullInt64{})
}

// NewTaskServing is NewTask serving request when it is valid (task.new's request), in place of the one SetTaskRequest would find.
func NewTaskServing(q Q, title, owner, openedBy string, parent int64, priority int64, expects string, timeoutS int64, reporter string,
	request sql.NullInt64) (int64, error) {
	var p, e, ts, r any
	if parent != 0 {
		p = parent
	}
	if expects != "" {
		e = expects
	}
	if timeoutS != 0 {
		ts = timeoutS
	}
	if reporter != "" {
		r = reporter
	}
	res, err := q.Exec("INSERT INTO tasks(title, owner, parent_task, opened_by, created_at, priority, expects, timeout_s, reporter) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		title, owner, p, openedBy, Now(), priority, e, ts, r)
	if err != nil {
		return 0, err
	}
	tid, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if request.Valid {
		_, err = q.Exec("UPDATE tasks SET request = ? WHERE id = ?", request, tid)
		return tid, err
	}
	return tid, SetTaskRequest(q, tid)
}

// LinkRequest links request rid to task tid and refreshes the task's sent_at.
func LinkRequest(q Q, tid, rid int64) error {
	if _, err := q.Exec("INSERT OR IGNORE INTO task_requests(task_id, request_id) VALUES (?, ?)", tid, rid); err != nil {
		return err
	}
	return RefreshSent(q, tid)
}

// RefreshSent keeps a task's sent_at: it is set once while a request that asks something is out on the task, cleared
// when none is left.
func RefreshSent(q Q, tid int64) error {
	_, err := q.Exec("UPDATE tasks SET sent_at = CASE WHEN EXISTS "+
		"(SELECT 1 FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = tasks.id "+
		"AND (r.state = 'queued' OR (r.state = 'landed' AND r.kind = 'task' AND r.target = tasks.owner AND r.queue_order IS NOT NULL))) "+
		"THEN COALESCE(sent_at, ?) ELSE NULL END WHERE id = ?", Now(), tid)
	return err
}

// refreshSentOfRequest runs RefreshSent on every task request rid is linked to.
func refreshSentOfRequest(q Q, rid int64) error {
	tids, err := IDs(q, "SELECT task_id FROM task_requests WHERE request_id = ?", rid)
	if err != nil {
		return err
	}
	for _, t := range tids {
		if err := RefreshSent(q, t); err != nil {
			return err
		}
	}
	return nil
}

// EndHeld makes the task no longer hold the landed delivery that asked owner (anyone when "") for it.
func EndHeld(q Q, tid int64, owner string) error {
	var o any
	if owner != "" {
		o = owner
	}
	_, err := store.ExecRequests(q, "UPDATE @requests SET queue_order = NULL WHERE state = 'landed' AND kind = 'task' AND queue_order IS NOT NULL "+
		"AND (? IS NULL OR target = ?) AND id IN (SELECT request_id FROM task_requests WHERE task_id = ?)", o, o, tid)
	return err
}

func unsend(q Q, tid int64) error {
	_, err := q.Exec("UPDATE tasks SET sent_at = NULL WHERE id = ?", tid)
	return err
}

// MarkTaskDone marks an open task done with evidence; true only if this call wrote the first evidence.
func MarkTaskDone(q Q, tid int64, evidence string) (bool, error) {
	res, err := q.Exec("UPDATE tasks SET done_evidence = ?, done_at = ? "+
		"WHERE id = ? AND done_evidence IS NULL AND discarded_by IS NULL", evidence, Now(), tid)
	if err != nil {
		return false, err
	}
	if err := unsend(q, tid); err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		return true, EndHeld(q, tid, "")
	}
	return false, nil
}

// StampTaskDelivered records that request rid reached its target's session, so the task it delivers to that
// same owner is delivered from now. Once.
func StampTaskDelivered(q Q, rid int64) error {
	_, err := q.Exec(string("UPDATE tasks SET delivered_at = ? WHERE delivered_at IS NULL AND owner = "+
		"(SELECT target FROM requests WHERE id = ? AND (kind = 'task' OR ("+actor.PersonSQL("target")+" AND COALESCE(kind, '') NOT IN ('say', 'report')))) AND id IN "+
		"(SELECT task_id FROM task_requests WHERE request_id = ?)"), Now(), rid, rid)
	return err
}

// SetTaskQueued approves a task to run (by set) or sends it back to draft (""), true only if it changed.
func SetTaskQueued(q Q, tid int64, by string) (bool, error) {
	if database, ok := q.(*sql.DB); ok {
		tx, err := database.BeginTx(context.Background(), nil)
		if err != nil {
			return false, err
		}
		defer func() { _ = tx.Rollback() }()
		changed, err := SetTaskQueued(tx, tid, by)
		if err != nil {
			return false, err
		}
		return changed, tx.Commit()
	}
	var res sql.Result
	var err error
	if by != "" {
		var parent sql.NullInt64
		if err := q.QueryRow("SELECT parent_task FROM tasks WHERE id = ?", tid).Scan(&parent); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if parent.Valid {
			if discarded, err := StoryDiscarded(q, parent.Int64); err != nil {
				return false, err
			} else if discarded {
				return false, fmt.Errorf("task T%d is discarded: it cannot take new work", parent.Int64)
			}
		}
		res, err = q.Exec("UPDATE tasks SET queued_by = ?, queued_at = ? WHERE id = ? AND "+OpenSQL+" AND queued_by IS NULL", by, Now(), tid)
	} else {
		res, err = q.Exec("UPDATE tasks SET queued_by = NULL, queued_at = NULL WHERE id = ? AND "+OpenSQL+" AND queued_by IS NOT NULL", tid)
	}
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		var parent sql.NullInt64
		if err := q.QueryRow("SELECT parent_task FROM tasks WHERE id = ?", tid).Scan(&parent); err != nil {
			return false, err
		}
		if parent.Valid {
			if _, err := SyncStoryAncestors(q, parent.Int64, by); err != nil {
				return false, err
			}
		}
	}
	return n > 0, nil
}

// AddBlock makes tid wait on blocksOn, and brings the blocker into the waiting task's request (inheritRequest).
func AddBlock(q Q, tid, blocksOn int64) error {
	if _, err := q.Exec("INSERT OR IGNORE INTO task_blocks(task_id, blocks_on, created_at) VALUES (?, ?, ?)", tid, blocksOn, Now()); err != nil {
		return err
	}
	return inheritRequest(q, tid, blocksOn)
}

// RemoveBlock deletes tid's wait on blocksOn, true only if there was one.
func RemoveBlock(q Q, tid, blocksOn int64) (bool, error) {
	res, err := q.Exec("DELETE FROM task_blocks WHERE task_id = ? AND blocks_on = ?", tid, blocksOn)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// BlocksOnIDs is the raw edges the task itself names.
func BlocksOnIDs(q Q, tid int64) ([]int64, error) {
	return IDs(q, "SELECT blocks_on FROM task_blocks WHERE task_id = ?", tid)
}

// TasksBlockedBy is every task with a block row naming tid, closed or not.
func TasksBlockedBy(q Q, tid int64) ([]int64, error) {
	return IDs(q, "SELECT task_id FROM task_blocks WHERE blocks_on = ? ORDER BY task_id", tid)
}

const openDecisionCardsSQL = "(SELECT MIN(l.request_id) FROM task_requests l JOIN tasks t ON t.id = l.task_id " +
	"WHERE t.owner GLOB 'p[0-9]*' AND t.discarded_by IS NULL AND t.done_evidence IS NULL GROUP BY t.id)"

// OpenDecisionCardIDs is the queued cards of the open decision tasks people hold, oldest first; about
// agent (its requester) when given, whose body starts with prefix when given, and is exactly body when hasBody.
func OpenDecisionCardIDs(q Q, agent, prefix string, body *string) ([]int64, error) {
	query := "SELECT id FROM requests WHERE " + actor.PersonSQL("target") + " AND state = 'queued' AND id IN " + openDecisionCardsSQL
	var args []any
	if agent != "" {
		query += " AND requester = ?"
		args = append(args, agent)
	}
	if prefix != "" {
		query += " AND substr(body, 1, ?) = ?"
		args = append(args, len([]rune(prefix)), prefix)
	}
	if body != nil {
		query += " AND body = ?"
		args = append(args, *body)
	}
	return IDs(q, query+" ORDER BY id", args...)
}

// TaskEdit is what EditTask writes; a nil field is left as it is. TimeoutS, given, always writes, and starts timeout_at from now only when
// the task is doing (IsDoing, the caller's read of that at the time), else leaves it paused.
type TaskEdit struct {
	Owner, Title       *string
	Reporter           *string
	Priority, TimeoutS *int64
	Estimate           *int64 // story points; 0 clears it
	IsDoing            bool
}

// EditTask writes a changed owner, reporter, title, priority, estimate or timeout, stamped with who and when. The caller has checked permission and
// that something changed; this only writes. A new owner has not had the task yet, so delivered_at and sent_at clear.
func EditTask(q Q, tid int64, by string, ed TaskEdit) error {
	now := Now()
	sets := []sqltext.SQL{"edited_by = ?", "edited_at = ?"}
	args := []any{by, now}
	if ed.Owner != nil {
		sets = append(sets, "owner = ?", "delivered_at = NULL", "sent_at = NULL", "run_as = NULL")
		args = append(args, *ed.Owner)
	}
	if ed.Reporter != nil {
		sets = append(sets, "reporter = ?")
		args = append(args, *ed.Reporter)
	}
	if ed.Title != nil {
		sets = append(sets, "title = ?")
		args = append(args, *ed.Title)
	}
	if ed.Priority != nil {
		sets = append(sets, "priority = ?")
		args = append(args, *ed.Priority)
	}
	if ed.Estimate != nil {
		var points any
		if *ed.Estimate != 0 {
			points = *ed.Estimate
		}
		sets = append(sets, "estimate = ?")
		args = append(args, points)
	}
	if ed.TimeoutS != nil {
		var at any
		if ed.IsDoing {
			at = now + *ed.TimeoutS
		}
		sets = append(sets, "timeout_s = ?", "timeout_at = ?", "timeout_left = NULL")
		args = append(args, *ed.TimeoutS, at)
	}
	args = append(args, tid)
	_, err := q.Exec(string("UPDATE tasks SET "+sqltext.Join(sets, ", ")+" WHERE id = ?"), args...)
	return err
}

// TasksToClock is every open task, since whether it is doing is not a column.
func TasksToClock(q Q) ([]*Task, error) {
	return taskRows(q, "SELECT "+taskCols+" FROM tasks WHERE done_evidence IS NULL AND discarded_by IS NULL ORDER BY id")
}

// MaxTaskTimeoutS is the longest timeout a task is given. DefaultTaskTimeoutS, what a task never given a timeout gets, is the same.
const (
	MaxTaskTimeoutS     = 4 * 3600
	DefaultTaskTimeoutS = MaxTaskTimeoutS
)

// AdvanceTaskTimeout starts, resumes or re-arms a task's clock: what a pause left, else timeout_s, from now;
// defaultS for a task never given one.
func AdvanceTaskTimeout(q Q, tid, now, defaultS int64) error {
	_, err := q.Exec("UPDATE tasks SET timeout_s = COALESCE(timeout_s, ?), timeout_at = ? + COALESCE(timeout_left, timeout_s, ?), timeout_left = NULL WHERE id = ?",
		defaultS, now, defaultS, tid)
	return err
}

// PauseTaskTimeout stops a task's clock: no deadline runs while a task is not doing or waits; what was left is kept for the resume,
// below zero once the box is over.
func PauseTaskTimeout(q Q, tid, now int64) error {
	_, err := q.Exec("UPDATE tasks SET timeout_left = timeout_at - ?, timeout_at = NULL WHERE id = ? AND timeout_at IS NOT NULL", now, tid)
	return err
}

// boxStartsOf is the events that start the time box of the task the SQL task names over: an edit of its timeout, and every way back to
// queued or draft.
func boxStartsOf(task sqltext.SQL) sqltext.SQL {
	return "FROM events WHERE " + eventTask + " = " + task + " AND (kind IN ('release_task', 'reopen_task', 'queue_task', 'draft_task') " +
		"OR kind = 'edit_task' AND json_valid(payload) AND json_extract(payload, '$.timeout') IS NOT NULL)"
}

// boxStarts is boxStartsOf task ?1.
var boxStarts = boxStartsOf("?1")

// BoxStartedAt is when task tid's time box last started over, 0 for never: the box counts from here.
func BoxStartedAt(q Q, tid int64) (int64, error) {
	var at int64
	err := q.QueryRow(string("SELECT COALESCE(MAX(ts), 0) "+boxStarts), tid).Scan(&at)
	return at, err
}

// Notices are the overrun notices of a task's current box: how many, how far over it was at the last, and that one's event id.
type Notices struct{ N, LastOver, LastID int64 }

// TimeoutNotices is the overrun notices task tid has had in its current box.
func TimeoutNotices(q Q, tid int64) (Notices, error) {
	all, err := TimeoutNoticesOf(q, []int64{tid})
	return all[tid], err
}

// TimeoutNoticesOf is TimeoutNotices of each of the tasks in one query; a task with none is absent.
func TimeoutNoticesOf(q Q, tids []int64) (map[int64]Notices, error) {
	out := map[int64]Notices{}
	if len(tids) == 0 {
		return out, nil
	}
	rows, err := q.Query(string("SELECT task, COUNT(*), COALESCE(MAX(over), 0), MAX(id) FROM (SELECT "+eventTask+" AS task, id, json_extract(payload, '$.over_s') AS over "+
		"FROM events WHERE kind = 'task_timeout_exceeded' AND "+eventTask+" IN ("+sqltext.Marks(len(tids))+")) x "+
		"WHERE id > (SELECT COALESCE(MAX(id), 0) "+boxStartsOf("x.task")+") GROUP BY task"), Args(tids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var n Notices
		if err := rows.Scan(&tid, &n.N, &n.LastOver, &n.LastID); err != nil {
			return nil, err
		}
		out[tid] = n
	}
	return out, rows.Err()
}

// Args is ids as query arguments.
func Args(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// FounderAsked is whether task tid has an ask of a person still open.
func FounderAsked(q Q, tid int64) (bool, error) {
	var one int
	err := q.QueryRow(string("SELECT 1 FROM task_requests l CROSS JOIN requests r ON l.request_id = r.id WHERE l.task_id = ? AND "+actor.PersonSQL("r.target")+" "+
		"AND COALESCE(r.kind, '') != 'say' AND r.state = 'queued' LIMIT 1"), tid).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// WaitersOn is the open tasks that wait on task tid, by id: those it blocks and its parent.
func WaitersOn(q Q, tid int64) ([]int64, error) {
	rows, err := q.Query("SELECT DISTINCT x.id FROM (SELECT task_id AS id FROM task_blocks WHERE blocks_on = ?1 AND task_id != ?1 "+
		"UNION ALL SELECT parent_task FROM tasks WHERE id = ?1 AND parent_task IS NOT NULL) x JOIN tasks w ON w.id = x.id "+
		"WHERE (w.own_part IS NULL OR EXISTS (SELECT 1 FROM task_blocks b WHERE b.task_id = w.id AND b.blocks_on = ?1)) AND "+
		"w.done_evidence IS NULL AND w.discarded_by IS NULL ORDER BY x.id", tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var w int64
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// TaskWaits is whether a task waits on something open: a task it is blocked by, or a child of its own.
func TaskWaits(q Q, tid int64) (bool, error) {
	on, err := TaskWaitsOn(q, tid)
	return len(on) > 0, err
}

// TaskWaitsOn is what a task waits on, open: the tasks it is blocked by, then its children, each once.
func TaskWaitsOn(q Q, tid int64) ([]int64, error) {
	bs, err := TaskBlockers(q, tid)
	if err != nil {
		return nil, err
	}
	kids, err := ImplicitChildWaits(q, tid)
	var out []int64
	for _, t := range append(bs, kids...) {
		if !slices.Contains(out, t.ID) {
			out = append(out, t.ID)
		}
	}
	return out, err
}

// ImplicitChildWaits returns open children only when the parent uses implicit child waits.
func ImplicitChildWaits(q Q, tid int64) ([]*Task, error) {
	var implicit bool
	if err := q.QueryRow("SELECT own_part IS NULL FROM tasks WHERE id = ?", tid).Scan(&implicit); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if !implicit {
		return nil, nil
	}
	return OpenChildTasks(q, tid)
}

// Overdue is whether a task's holder was told it ran past its timeout and nobody has answered since: its clock runs over, and the box it
// was told about is the one in force (an edit of the timeout or a release starts a new one).
func Overdue(q Q, t *Task, now int64) (bool, error) {
	if !t.TimeoutAt.Valid || t.TimeoutAt.Int64 > now {
		return false, nil
	}
	n, err := TimeoutNotices(q, t.ID)
	return n.N > 0, err
}

// RanOver is Overdue for a task whose clock may be paused (one waiting behind the current task): past its box by what the pause left.
func RanOver(q Q, t *Task, now int64) (bool, error) {
	var past bool
	if err := q.QueryRow("SELECT COALESCE(timeout_at <= ?, timeout_left <= 0, 0) FROM tasks WHERE id = ?", now, t.ID).Scan(&past); err != nil {
		return false, err
	}
	n, err := TimeoutNotices(q, t.ID)
	return past && n.N > 0, err
}

// AllTasks lists every task, by priority then id.
func AllTasks(q Q) ([]*Task, error) {
	return taskRows(q, "SELECT "+taskCols+" FROM tasks ORDER BY priority, id")
}

// HolderOf is what kind of holder a task's owner is, for verdict.Overdue.
func HolderOf(owner string) verdict.Holder {
	switch {
	case actor.IsPerson(owner):
		return verdict.FounderHolds
	case owner == Gate:
		return verdict.GateHolds
	}
	return verdict.AgentHolds
}

// TaskBrief is the task's first linked request, the one that carries its brief when its opener wrote it (requester is OpenedBy);
// rid 0 when none is linked.
func TaskBrief(q Q, tid int64) (rid int64, requester, body string, err error) {
	err = q.QueryRow("SELECT r.id, r.requester, COALESCE(r.body, ''), l.rowid FROM task_requests l JOIN requests r ON r.id = l.request_id "+
		"WHERE l.task_id = ? ORDER BY l.rowid LIMIT 1", tid).Scan(&rid, &requester, &body, new(int64))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", "", nil
	}
	return rid, requester, body, err
}

// TaskPerson is the person task tid answers to (addr.TaskPerson).
func TaskPerson(q Q, tid int64) (string, error) { return addr.TaskPerson(q, tid) }

// People are the keys of the people not removed, oldest first.
func People(q Q) ([]string, error) {
	rows, err := q.Query("SELECT id FROM people WHERE removed_at IS NULL ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, actor.Key(actor.Person, id))
	}
	return out, rows.Err()
}
