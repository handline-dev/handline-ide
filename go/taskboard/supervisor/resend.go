package supervisor

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// StandingS is how long a free agent may leave a queued task of its own standing before the daemon sends it again.
const StandingS = 1800

// standing is whether queued task t, waiting why (able: its agent looks able to take it), stands with nothing to wake it: its agent is free
// and may be given work, and either it looks able to take the task or it answered without finishing it and has no other task to start. A
// task someone else has the turn on is theirs to move.
func (e *Env) standing(q db.Q, t *db.Task, why string, able bool) bool {
	agent := t.Acting
	answered := why == answeredSkip(agent)
	neverGiven := able && why == states.Ready
	if agent != t.Owner || (!answered && !neverGiven) || must(db.TaskState(q, t)) != "queued" {
		return false
	}
	if answered && len(must(db.WaitingTasks(q, agent))) > 0 {
		return false
	}
	if e.ownerCause(q, agent) != "owner" || e.Paused != nil && len(e.Paused()) > 0 {
		return false
	}
	return e.LoadHeld == nil || len(e.LoadHeld(agent)) == 0
}

// sendAgain makes standing task t due and delivers it by the path every delivery takes, as one counted try (db.CountTry): after the last,
// whoever the task answers to is told once and it is left alone. False when the next try is not due yet.
func (e *Env) sendAgain(q db.Q, t *db.Task, why string, now int64) bool {
	agent := t.Acting
	chase := db.Chase{Task: t.ID, Agent: agent, Cause: "standing"}
	if !must(db.TriesOf(q, chase)).Due(StandingS, now) {
		return false
	}
	_, ok, err := e.Try(q, chase, "it still stands with a free agent, not started, finished, blocked or handed on", now)
	check(err)
	if !ok {
		return true
	}
	if why == answeredSkip(agent) {
		must(db.AddEvent(q, "daemon", "task_resent", db.KV{K: "task_id", V: t.ID}, db.KV{K: "after_request", V: must(db.NewestRequest(q))}))
	}
	_, _, err = e.AdvanceCurrentTask(q, agent)
	check(err)
	check(db.SetCursor(q, "notify:"+agent, 0)) // a message queued and never typed is told again
	e.Push(q, agent, 0)
	e.log("  %s: T%d stood for %d min with it free - sent again", agent, t.ID, StandingS/60)
	return true
}
