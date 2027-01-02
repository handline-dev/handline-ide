package supervisor

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
)

// Delivering queued requests: picking the head, telling the agent.

const sayKind = "say"

// teamRead is whether the team can be read now: nothing is delivered to agent until it can be. The log says so once per spell.
func (e *Env) teamRead(q db.Q, agent string) bool {
	hold := "edgehold:" + agent
	if _, err := team.LoadTeam(e.Home); err != nil {
		if must(db.Cursor(q, hold)) == 0 {
			check(db.SetCursor(q, hold, 1))
			e.log("  %s: nothing delivered - the team cannot be read (%v)", agent, err)
		}
		return false
	}
	if must(db.Cursor(q, hold)) != 0 {
		check(db.SetCursor(q, hold, 0))
	}
	return true
}

// headTaskBlocked is db.HeadTaskBlocked.
func (e *Env) headTaskBlocked(q db.Q, agent string, head *db.Request) bool {
	return must(db.HeadTaskBlocked(q, agent, head))
}

// EffectiveHead is db.EffectiveHead: the first request past every blocked head.
func (e *Env) effectiveHead(q db.Q, agent string) *db.Request {
	return must(db.EffectiveHead(q, agent))
}

// EffectiveTaskHead is db.EffectiveTaskHead: the first task delivery past every blocked one.
func (e *Env) effectiveTaskHead(q db.Q, agent string) *db.Request {
	return must(db.EffectiveTaskHead(q, agent))
}

// holdBack says once per reason why head is not typed at the agent yet; always false, the delivery's answer.
func (e *Env) holdBack(agent string, head *db.Request, why string) bool {
	return e.holdBackAs(agent, head, noted{why: why})
}

// holdBackAs is holdBack with what the words come from (noted.cause, noted.symptom), for a task's wait.
func (e *Env) holdBackAs(agent string, head *db.Request, note noted) bool {
	why := note.why
	e.noteHeld(agent, note)
	e.mu.Lock()
	same := e.held[agent] == why
	e.held[agent] = why
	e.mu.Unlock()
	if !same {
		e.log("  %s: request %d is held - %s", agent, head.ID, why)
	}
	return false
}

func (e *Env) forgetHeld(agent string) {
	e.init()
	e.mu.Lock()
	delete(e.held, agent)
	e.mu.Unlock()
	e.NoteHold(agent, "", false)
}

// untoldBehind is the tasks behind head that nobody has told the agent about and that are not themselves blocked on record, in queue order.
func (e *Env) untoldBehind(q db.Q, agent string, head *db.Request) []*db.Request {
	var out []*db.Request
	for _, r := range must(db.QueuedFor(q, agent)) {
		if r.Kind.String == "task" && r.ID != head.ID && !r.DeliveredAt.Valid && !r.OnItsWay() && !e.headTaskBlocked(q, agent, r) {
			out = append(out, r)
		}
	}
	return out
}

// BatchEveryS: what is queued for an agent goes out together, once a minute, not one task at a time. When the last batch went out is
// batch:<agent> in the db, so a restart neither sends early nor forgets what is still owed.
const BatchEveryS = 60

func urgent(r *db.Request) bool { return actor.IsPerson(r.Requester) || r.TellsNow() }

func (e *Env) batchDue(q db.Q, agent string, rows []*db.Request, freshSession bool) bool {
	if freshSession {
		return true // a session that knows nothing of its queue (new, or voided): not a batch
	}
	for _, r := range rows {
		if urgent(r) {
			return true
		}
	}
	return e.now()-must(db.Cursor(q, "batch:"+agent)) >= BatchEveryS
}

// DeliverQueued tells an agent about the tasks queued for it, only tasks: a message is typed at once (TellNow). Everything not yet told
// goes out as one message once a minute, or at once when it holds the founder's request or one marked send-now; only one task is the
// agent's to do at a time, the rest are told so it knows what is queued. Whatever holds the batch back is logged, once per reason.
func (e *Env) DeliverQueued(q db.Q, agent string) (sent bool, err error) {
	defer Catch(&err)
	if !e.teamRead(q, agent) {
		return false, nil
	}
	head := e.effectiveTaskHead(q, agent)
	if head == nil {
		e.forgetHeld(agent)
		return false, nil
	}
	if wake := must(db.WakeLaunchOf(q, agent)); wake != nil && wake.Request == head.ID {
		return false, nil
	}
	check(db.HoldHead(q, agent))
	changed := e.sessionChanged(q, agent)
	headDue := must(db.Cursor(q, "notify:"+agent)) != head.ID || changed
	if headDue && !changed && head.State == "landed" {
		if e.FreshHeld != nil && must(e.FreshHeld(q, agent, head.ID)) {
			return e.holdBack(agent, head, "held for the fresh session that starts before it"), nil
		}
		// Already typed into the running session. A send-now task was told as the one to do, so becoming the head is not news; one told
		// only in a batch behind an earlier head was told as queued, so its turn comes with a word that it is now the one to start.
		check(db.SetCursor(q, "notify:"+agent, head.ID))
		if !head.SendNow.Valid && e.Agents.Live(agent) && e.structuredAgent(agent) && e.handingOff(q, agent, head) == "" {
			e.typeSay(q, agent, fmt.Sprintf("%s is your task now, the one before it ended: start it. `hl read %s` shows it whole.", head.Name(q), head.Name(q)), db.News("next task told in a batch"))
			return true, nil
		}
		headDue = false
	}
	if headDue && must(db.ToldAhead(q, agent, head.ID)) && !changed {
		// Told already, out of turn, to the session that is running; becoming the head is not news.
		check(db.SetCursor(q, "notify:"+agent, head.ID))
		headDue = false
	}
	headDue = headDue && !head.OnItsWay() // with a session, or one that ended: LandingSweep says which
	var aheadOf *db.Request
	var batch []*db.Request
	if headDue {
		batch = append([]*db.Request{head}, e.untoldBehind(q, agent, head)...)
	} else {
		// The head was told and is still open: what is behind it is told as a batch.
		aheadOf = head
		batch = e.untoldBehind(q, agent, head)
		if len(batch) == 0 {
			e.forgetHeld(agent)
			return false, nil
		}
		head = batch[0]
	}
	fresh := headDue && (e.sessionChanged(q, agent) || must(db.Cursor(q, "notify:"+agent)) == 0)
	if !e.batchDue(q, agent, batch, fresh) {
		return false, nil // collected; goes out when the minute is up
	}
	if why := e.handingOff(q, agent, batch...); why != "" {
		return e.holdBack(agent, head, why), nil
	}
	if e.FreshHeld != nil && must(e.FreshHeld(q, agent, head.ID)) {
		return e.holdBack(agent, head, "held for the fresh session that starts before it"), nil
	}
	if why := e.branchWait(q, agent, batch); why != "" {
		return e.holdBack(agent, head, why), nil
	}
	// Only a structured or peer session takes a write; nothing is typed at a terminal.
	if !e.structuredAgent(agent) || !e.Agents.Live(agent) {
		return e.holdBackAs(agent, head, noted{why: "no live session", symptom: true}), nil
	}
	// The founder's pause holds every task but those that pass it (db.PassesPause), mid-turn too: told, it is new work. Only those are
	// told, and while the pause or no device On holds the gate is not asked after: they skip its machine reasons and CPU limit too, as
	// a person's message does.
	var paused hold.List
	if e.Paused != nil {
		paused = e.Paused()
	}
	if len(paused) > 0 {
		var going []*db.Request
		for _, r := range batch {
			if must(db.PassesPause(q, r)) {
				going = append(going, r)
			}
		}
		if len(going) == 0 {
			return e.holdBack(agent, head, paused.Text()), nil
		}
		batch, head = going, going[0]
	}
	// Past its turn with its own subagents running, an agent is given nothing new until they end: only a send-now task is told.
	if why := e.SubagentWait(agent, e.now()); why != "" {
		var going []*db.Request
		for _, r := range batch {
			if r.SendNow.Valid {
				going = append(going, r)
			}
		}
		if len(going) == 0 {
			return e.holdBack(agent, head, why), nil
		}
		batch, head = going, going[0]
	}
	// A task for an agent at its prompt waits while the gate holds it (the pause, a workspace hold, or its machine for a new session); one
	// mid-turn is told.
	if e.LoadHeld != nil && !e.midTurn(agent) && len(paused) == 0 {
		if why := e.LoadHeld(agent); len(why) > 0 {
			return e.holdBackAs(agent, head, noted{why: why.Text(), cause: why.First().WaitCause()}), nil
		}
	}
	depth := 0
	for _, r := range must(db.QueuedFor(q, agent)) {
		if r.Kind.String == "task" {
			depth++
		}
	}
	if sent = e.tellBatch(q, agent, batch, depth, aheadOf, aheadOf != nil); sent {
		check(db.SetCursor(q, "batch:"+agent, e.now()))
		e.forgetHeld(agent)
	}
	return sent, nil
}

// branchWait is why a batch of requests waits for the branch of a task in it to reach the machine agent runs on; "" when none does.
func (e *Env) branchWait(q db.Q, agent string, batch []*db.Request) string {
	if e.BranchHeld == nil {
		return ""
	}
	for _, r := range batch {
		if r.Kind.String != "task" {
			continue
		}
		if why := e.BranchHeld(q, agent, r.ID); why != "" {
			return why
		}
	}
	return ""
}

// BranchWait is why a wake of agent waits for the branch of the task at the head of its queue to reach the machine the agent runs on: ""
// when it does not, or when something else is waiting to be told, which the wake goes on for with the task left out of its prompt.
func (e *Env) BranchWait(q db.Q, agent string) string {
	if e.BranchHeld == nil {
		return ""
	}
	head := e.effectiveTaskHead(q, agent)
	if head == nil || head.Kind.String != "task" {
		return ""
	}
	why := e.BranchHeld(q, agent, head.ID)
	if why == "" {
		return ""
	}
	for _, r := range must(db.SendNowPending(q, agent)) {
		if r.ID != head.ID && !e.taskBranchHeld(q, agent, r) {
			return ""
		}
	}
	return why
}
