package supervisor

import (
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// A message told to an agent's session at once (TellNow). Nothing here waits for idle: the session queues a line sent mid-turn and reads it
// once the turn ends. Only a closed or missing session holds a message, and a closed session is woken first. What is held stays owed on its
// row, and the tick tries again. Tasks are not messages: they keep DeliverQueued's one-at-a-time rule.

// TellNow tells an agent about request rid at once: the notice goes out even mid-turn, and only a screen
// blocker, the wall or a closed session holds it. What is held stays on its row, undelivered, and the tick tries again (TellUndelivered); the
// row is marked delivered only once it is typed, so it can be withdrawn until then and counts as owed until then. The founder's pause holds
// one an agent or the daemon sends to an agent not mid-turn. Tasks do not come here, except one marked send-now. Returns what happened.
func (e *Env) TellNow(q db.Q, rid int64) (what string, err error) {
	defer Catch(&err)
	row := must(db.GetRequest(q, rid))
	if row == nil || row.State != "queued" {
		return "no longer queued", nil
	}
	agent := row.Target
	if actor.IsPerson(agent) || !e.registered(agent) {
		return "not an agent", nil
	}
	if !e.teamRead(q, agent) {
		return "held: the team cannot be read", nil
	}
	// A structured agent has no terminal to look for: starting it opens its session. A closed one of either kind is woken here, not left
	// to the next tick.
	state := stateOf(q, agent)
	if !e.openSession(agent, state) {
		e.Lifecycle.StartForWork(q, agent)
		state = stateOf(q, agent)
	}
	if state.Closed() {
		e.Lifecycle.WakeAgent(q, agent)
	}
	// A resume's first prompt may already have told it; a fresh start does not.
	row = must(db.GetRequest(q, rid))
	if row.State != "queued" {
		return "answered meanwhile", nil
	}
	if row.DeliveredAt.Valid || row.OnItsWay() {
		return "already told", nil
	}
	// A task handed on is marked send-now; it waits for a fresh session as a queued one does (DeliverQueued), mid-turn too.
	if row.Kind.String == "task" {
		check(db.HoldHead(q, agent))
	}
	if row.Kind.String == "task" && e.FreshHeld != nil && must(e.FreshHeld(q, agent, rid)) {
		const why = "held for the fresh session that starts before it"
		e.NoteHold(agent, why, notContestable) // renewed each tick mid-turn, where DeliverQueued does not run
		return why, nil
	}
	if row.Kind.String == "task" && e.BranchHeld != nil {
		if why := e.BranchHeld(q, agent, rid); why != "" {
			e.NoteHold(agent, why, notContestable)
			return why, nil
		}
	}
	if e.Paused != nil && !actor.IsPerson(row.Requester) && !e.midTurn(agent) {
		if why := e.Paused(); len(why) > 0 {
			return "held: " + why.Text(), nil // stays undelivered; TellUndelivered tells it after the pause
		}
	}
	if e.structuredAgent(agent) {
		return e.tellStructured(q, row, delivery.Now)
	}
	return "queued - no live session; told when it is up", nil
}

// TellUndelivered tells, each tick, the messages nobody has told the agent yet: one that reached it while it had no session.
// Tasks are not these, unless marked send-now: they keep their own turn.
func (e *Env) TellUndelivered(q db.Q, agent string) (err error) {
	defer Catch(&err)
	state := stateOf(q, agent)
	if !e.openSession(agent, state) || state.Closed() {
		return nil // starting or waking it is the supervisor's own step, with its own gates
	}
	for _, row := range must(db.UndeliveredFor(q, agent)) {
		if row.Kind.String != "task" || row.SendNow.Valid {
			if _, err := e.TellNow(q, row.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
