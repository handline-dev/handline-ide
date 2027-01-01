package tick

import (
	"cmp"
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// FreshKind is the kind a handoff before an unrelated next task carries (FreshDue): not a wall and not a full context, so it parks for
// no time and wakes at once.
const FreshKind = states.FreshTaskKind

// cacheLive is the prompt cache of an open session: in use, so never run out.
const cacheLive = false

// FreshDue is whether this agent is owed a fresh session before its next task: its session is open, it closed a task (done, or handed
// on) since its last session began or was handed off, it has no task in progress, and the session ends before the task at the head of
// its queue (restarts). A task that only waits (blocked, or on another's turn) is not in progress. A level read from the record, never
// an edge: due on every tick until a handoff or a new session comes after the close; the delivery holds the head while it is due
// (FreshHeld), so the task goes to the new session.
func FreshDue(q db.Q, agent string, row *db.AgentState, largeContext func() bool) bool {
	return row != nil && !row.Closed() && (movedOwed(q, agent) || freshOwed(q, agent, cacheLive, largeContext) || personOwed(q, agent))
}

// PlaceDue is whether this agent's idle session ends before its next task, which starts on another machine than the one the session
// runs on (relocates): its session is open and the head is its current task or it has none in progress. Relocates keeps work in progress
// on its session's device. A level read, held for like FreshDue.
func PlaceDue(q db.Q, agent string, row *db.AgentState, relocates func(agent string) bool) bool {
	if row == nil || row.Closed() {
		return false
	}
	return placeOwed(q, agent, relocates)
}

func placeOwed(q db.Q, agent string, relocates func(agent string) bool) bool {
	head := must(db.EffectiveTaskHead(q, agent))
	if head == nil {
		return false
	}
	if inProgress(q, agent) {
		current, held := must2(db.CurrentTask(q, agent))
		matches := false
		for _, task := range must(db.TasksForRequest(q, head.ID)) {
			matches = matches || held && task.ID == current
		}
		if !matches {
			return false
		}
	}
	return relocates(agent)
}

// PlaceHeld is whether the delivery holds a task told to agent for the new session PlaceDue says it is owed; the same bounds as FreshHeld.
func PlaceHeld(q db.Q, agent string, applies func(*db.AgentState) bool, relocates func(agent string) bool) (held bool, err error) {
	err = guard(func() {
		row := must(db.GetAgentState(q, agent))
		if row == nil || row.State == states.Stalled || must(db.CompactDueSince(q, agent)) != 0 {
			return
		}
		pane, open := row.Session()
		if open && !applies(row) || !open && pane == "" {
			return
		}
		held = placeOwed(q, agent, relocates)
	})
	return held, err
}

// FreshOwed is FreshDue for a closed agent's wake: the wake starts the new session rather than resume the one that closed the task.
// cacheGone is whether the closed session's prompt cache has run out (the wake's own reading).
func FreshOwed(q db.Q, agent string, cacheGone bool, largeContext func() bool) (owed bool, err error) {
	err = guard(func() {
		owed = movedOwed(q, agent) || freshOwed(q, agent, cacheGone, largeContext) || personOwed(q, agent)
	})
	return owed, err
}

// movedOwed ends an old session before a moved claim takes its first worktree.
func movedOwed(q db.Q, agent string) bool {
	task, held := must2(db.CurrentTask(q, agent))
	if !held || task == 0 {
		return false
	}
	return movedTaskOwed(q, agent, must(db.GetTask(q, task)))
}

func movedTaskOwed(q db.Q, agent string, task *db.Task) bool {
	if task == nil || task.Ended() || task.Acting != agent || must(db.TaskWaits(q, task.ID)) {
		return false
	}
	return must(workrefs.NeedsStart(q, task.ID))
}

// personOwed is whether the task at the head of agent's queue runs as another person than the one its session's account is held by: an
// account cannot change inside a session, so the task starts a new one. A level read, like freshOwed: it holds while the session is
// that other person's, so a task another person took over starts apart from the one before it, and the next task, which runs as its
// owner again, apart from that.
func personOwed(q db.Q, agent string) bool {
	if inProgress(q, agent) {
		return false
	}
	head := must(db.EffectiveTaskHead(q, agent))
	if head == nil {
		return false
	}
	for _, next := range must(db.TasksForRequest(q, head.ID)) {
		if next.Acting == agent && must(team.SessionIsOtherPerson(q, agent, next.ID)) {
			return true
		}
	}
	return false
}

func freshOwed(q db.Q, agent string, cacheGone bool, largeContext func() bool) bool {
	began := sessionBegan(q, agent)
	var doneBound, handoffBound sqltext.SQL
	args := []any{agent}
	if began.Valid {
		doneBound = " AND done_at > ?2"
		handoffBound = " AND ts > ?2"
		args = append(args, began.Int64)
	}
	var last sql.NullInt64 // the task it closed last
	var closed int64       // and when
	// Keep the old scan order for closes in the same second: done tasks before handoffs, then the order of each original index.
	err := q.QueryRow(string("SELECT task_id, at FROM (SELECT id AS task_id, done_at AS at, 0 AS source_order, NULL AS request_id, id AS row_id "+
		"FROM tasks WHERE owner = ?1 AND done_evidence IS NOT NULL AND done_at IS NOT NULL"+doneBound+" "+
		"UNION ALL SELECT json_extract(payload, '$.task_id'), ts, 1, json_extract(payload, '$.request_id'), id FROM events "+
		"WHERE kind = 'task_handoff' AND json_valid(payload) AND json_extract(payload, '$.from') = ?1"+handoffBound+") "+
		"ORDER BY at DESC, source_order, request_id, row_id LIMIT 1"), args...).Scan(&last, &closed)
	if err == sql.ErrNoRows {
		return false
	}
	check(err)
	if inProgress(q, agent) {
		return false
	}
	head := must(db.EffectiveTaskHead(q, agent))
	if head == nil {
		return false // nothing to start fresh for yet: decided when the next task comes
	}
	var prev *db.Task
	if last.Valid {
		prev = must(db.GetTask(q, last.Int64))
	}
	from := sessionFrom(q, agent, cmp.Or(began.Int64, closed))
	return restartsFor(q, agent, prev, head.ID, from, cacheGone, largeContext)
}

// restartsFor is whether agent's session, which began at from and worked task prev last, ends before request rid: rid carries a task
// of agent's that restarts says the session does not go on into.
func restartsFor(q db.Q, agent string, prev *db.Task, rid, from int64, cacheGone bool, largeContext func() bool) bool {
	for _, next := range must(db.TasksForRequest(q, rid)) {
		if next.Acting == agent && restarts(q, agent, prev, next, from, cacheGone, largeContext) {
			return true
		}
	}
	return false
}

// restarts is the one answer to whether agent's session, which began at from, ends at the close of task prev before task next rather
// than carry on to its context limit: next is not the session's (related to prev, waiting on prev, or worked by agent since from), and
// either no person talked with the session, its cache ran out, or its context is large and nobody spoke since it took prev.
func restarts(q db.Q, agent string, prev, next *db.Task, from int64, cacheGone bool, largeContext func() bool) bool {
	if related(prev, next) {
		return false
	}
	var prevID int64
	if prev != nil {
		prevID = prev.ID
	}
	ours, spokenAt, takenAt := must3(db.SessionTies(q, agent, next.ID, prevID, from))
	if ours {
		return false
	}
	if cacheGone || !spokenAt.Valid {
		return true
	}
	return takenAt.Valid && spokenAt.Int64 < takenAt.Int64 && largeContext != nil && largeContext()
}

// sessionBegan is the later of agent's last handoff and its last session start, a resume included. A compaction's SessionStart is not
// one: it is the same conversation, whose summary is of the old work.
func sessionBegan(q db.Q, agent string) (began sql.NullInt64) {
	check(q.QueryRow("SELECT MAX(at) FROM (SELECT MAX(updated) AS at FROM handoff WHERE agent = ? "+
		"UNION ALL SELECT MAX(ts) FROM events WHERE agent = ? AND kind = 'SessionStart' "+
		"AND COALESCE(json_extract(payload, '$.source'), '') != 'compact')", agent, agent).Scan(&began))
	return began
}

// sessionFrom is when agent's conversation began: its last fresh start, as a resume keeps the conversation; fallback when none is kept.
func sessionFrom(q db.Q, agent string, fallback int64) int64 {
	var at sql.NullInt64
	check(q.QueryRow("SELECT MAX(ts) FROM session_starts WHERE agent = ? AND resumed = 0", agent).Scan(&at))
	if at.Valid {
		return at.Int64
	}
	return fallback
}

// FreshHeld is whether the delivery holds request rid, a task told to agent, for a fresh session: FreshDue, or the agent works a task now
// and its session ends before rid's task (restarts), so it waits for the fresh session that follows that task's end. Only while the tick can hand the
// agent off (applies is the tick's TriggersApply, and the agent is not stalled) and no context compact is due, which goes first. A failure
// is the error.
func FreshHeld(q db.Q, agent string, rid int64, applies func(*db.AgentState) bool, largeContext func() bool) (held bool, err error) {
	err = guard(func() {
		row := must(db.GetAgentState(q, agent))
		if row == nil || !applies(row) || row.State == states.Stalled || must(db.CompactDueSince(q, agent)) != 0 {
			return
		}
		held = FreshDue(q, agent, row, largeContext) || behindUnrelatedWork(q, agent, rid, largeContext)
	})
	return held, err
}

// behindUnrelatedWork: agent's current task is in progress and rid carries a task of agent's that the session ends before (restarts). A person's request (the
// founder's answer on a task) is never held behind it. It lasts while the session is open: a closed agent holding its task resumes and is
// told.
func behindUnrelatedWork(q db.Q, agent string, rid int64, largeContext func() bool) bool {
	if !inProgress(q, agent) {
		return false
	}
	if r := must(db.GetRequest(q, rid)); r == nil || actor.IsPerson(r.Requester) {
		return false
	}
	tid, _ := must2(db.CurrentTask(q, agent))
	cur := must(db.GetTask(q, tid))
	return restartsFor(q, agent, cur, rid, sessionFrom(q, agent, sessionBegan(q, agent).Int64), cacheLive, largeContext)
}

// inProgress: the agent's current task is open, its own to act on, waits on nothing, and in its hand (db.InHand). A done or a new task
// makes the next one current before anything tells it: that is the task a fresh session is for, not work in progress.
func inProgress(q db.Q, agent string) bool {
	tid, ok := must2(db.CurrentTask(q, agent))
	if !ok {
		return false
	}
	t := must(db.GetTask(q, tid))
	if t == nil || t.Ended() || t.Acting != agent || must(db.TaskWaits(q, tid)) {
		return false
	}
	return must(db.InHand(q, agent, tid))
}

func related(a, b *db.Task) bool {
	if a == nil {
		return false
	}
	pa, pb := a.ParentTask, b.ParentTask
	return a.ID == b.ID || pa.Valid && pb.Valid && pa.Int64 == pb.Int64 || pa.Valid && pa.Int64 == b.ID || pb.Valid && pb.Int64 == a.ID
}
