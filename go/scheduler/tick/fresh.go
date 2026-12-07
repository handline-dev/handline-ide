package tick

import (
	"cmp"
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
)

const (
	// FreshKey (fresh_after_task: true) starts a new session between unrelated tasks (FreshDue): the context handoff, before the next
	// task is delivered. The agent's own setting, else config.yaml's; off by default.
	FreshKey = states.FreshAfterTaskKey
	// FreshKind is the kind a handoff for it carries: not a wall and not a full context, so it parks for no time and wakes at once.
	FreshKind = "task_done"
	// freshDefault is FreshKey when nothing sets it.
	freshDefault = false
)

// FreshDue is whether this agent is owed a fresh session before its next task: its switch is on (its own, else config.yaml's), its
// session is open, it closed a task (done, or handed on) since its last session began or was handed off, it has no task in progress, and
// the task at the head of its queue is not the session's (sessionsTask). A task that only waits (blocked, or on another's turn) is not in progress. A level read
// from the record, never an edge: due on every tick until a handoff or a new session comes after the close; the delivery holds the head
// while it is due (FreshHeld), so the task goes to the new session.
func FreshDue(q db.Q, cfg Config, agent string, row *db.AgentState) bool {
	return row != nil && !closedAt(row) && freshOwed(q, cfg, agent)
}

// FreshOwed is FreshDue for a closed agent's wake: the wake starts the new session rather than resume the one that closed the task.
func FreshOwed(q db.Q, cfg Config, agent string) (owed bool, err error) {
	err = guard(func() { owed = freshOwed(q, cfg, agent) })
	return owed, err
}

func freshOwed(q db.Q, cfg Config, agent string) bool {
	if !freshOn(cfg, agent) {
		return false
	}
	var last sql.NullInt64 // the task it closed last
	var closed int64       // and when
	err := q.QueryRow("SELECT id, at FROM (SELECT id, done_at AS at FROM tasks WHERE owner = ? AND done_evidence IS NOT NULL AND done_at IS NOT NULL "+
		"UNION ALL SELECT json_extract(payload, '$.task_id'), ts FROM events "+
		"WHERE kind = 'task_handoff' AND json_valid(payload) AND json_extract(payload, '$.from') = ?) "+
		"ORDER BY at DESC LIMIT 1", agent, agent).Scan(&last, &closed)
	if err == sql.ErrNoRows {
		return false
	}
	check(err)
	began := sessionBegan(q, agent)
	if began.Valid && closed <= began.Int64 {
		return false
	}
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
	for _, next := range must(db.TasksForRequest(q, head.ID)) {
		if next.Acting == agent && !sessionsTask(q, agent, prev, next, from) {
			return true
		}
	}
	return false
}

// sessionBegan is the later of agent's last handoff and its last session start, a resume included.
func sessionBegan(q db.Q, agent string) (began sql.NullInt64) {
	check(q.QueryRow("SELECT MAX(at) FROM (SELECT MAX(updated) AS at FROM handoff WHERE agent = ? "+
		"UNION ALL SELECT MAX(ts) FROM events WHERE agent = ? AND kind = 'SessionStart')", agent, agent).Scan(&began))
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

// sessionsTask is whether next is work of agent's session, which began at from: related to task prev, or worked by agent since from.
func sessionsTask(q db.Q, agent string, prev, next *db.Task, from int64) bool {
	return related(prev, next) || must(db.WorkedSince(q, agent, next.ID, from))
}

// FreshHeld is whether the delivery holds request rid, a task told to agent, for a fresh session: FreshDue, or the agent works a task now
// and rid's task is unrelated to it, so it waits for the fresh session that follows that task's end. Only while the tick can hand the
// agent off (applies is the tick's TriggersApply, and the agent is not stalled) and no context compact is due, which goes first. A failure
// is the error.
func FreshHeld(q db.Q, cfg Config, agent string, rid int64, applies func(*db.AgentState) bool) (held bool, err error) {
	err = guard(func() {
		row := must(db.GetAgentState(q, agent))
		if row == nil || !applies(row) || row.State == states.Stalled || must(db.CompactDueSince(q, agent)) != 0 {
			return
		}
		held = FreshDue(q, cfg, agent, row) || freshOn(cfg, agent) && behindUnrelatedWork(q, agent, rid)
	})
	return held, err
}

// behindUnrelatedWork: agent's current task is in progress and rid carries a task of agent's that is not the session's (sessionsTask). A person's request (the
// founder's answer on a task) is never held behind it. It lasts while the session is open: a closed agent holding its task resumes and is
// told.
func behindUnrelatedWork(q db.Q, agent string, rid int64) bool {
	if !inProgress(q, agent) {
		return false
	}
	if r := must(db.GetRequest(q, rid)); r == nil || actor.IsPerson(r.Requester) {
		return false
	}
	tid, _ := must2(db.CurrentTask(q, agent))
	cur := must(db.GetTask(q, tid))
	from := sessionFrom(q, agent, sessionBegan(q, agent).Int64)
	for _, next := range must(db.TasksForRequest(q, rid)) {
		if next.Acting == agent && !sessionsTask(q, agent, cur, next, from) {
			return true
		}
	}
	return false
}

func freshOn(cfg Config, agent string) bool {
	if b, ok := cfg.AgentConfig(agent)[FreshKey].(bool); ok {
		return b
	}
	return cfg.Flag(FreshKey, freshDefault)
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
