package supervisor

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
)

// Delivering queued requests: checking the routing edge, picking the head, telling the agent.

const sayKind = "say"

// EnforceEdges checks every request still waiting for the agent against the founder's routing table. A request whose edge the table does
// not allow is denied before anyone is told of it. False when the team cannot be read: nothing is delivered until it can be. A request from a name that is not a registered agent (the system's own) is not an
// agent's edge.
func (e *Env) EnforceEdges(q db.Q, agent string) (ok bool, err error) {
	defer Catch(&err)
	hold := "edgehold:" + agent
	t, lerr := team.LoadTeam(e.Home)
	if lerr != nil {
		if must(db.Cursor(q, hold)) == 0 {
			check(db.SetCursor(q, hold, 1))
			e.log("  %s: nothing delivered - the team cannot be read (%v)", agent, lerr)
		}
		return false, nil
	}
	if must(db.Cursor(q, hold)) != 0 {
		check(db.SetCursor(q, hold, 0))
	}
	for _, r := range must(db.QueuedFor(q, agent)) {
		if r.EdgeOK.Int64 != 0 {
			continue
		}
		if _, known := t.Agents[r.Requester]; !known {
			check(db.ClearEdge(q, r.ID))
			continue
		}
		d := t.Route(r.Requester, r.Target, int(r.ChainDepth))
		if d.Allowed {
			check(db.ClearEdge(q, r.ID))
			continue
		}
		must(db.CloseIfQueued(q, r.ID, "denied", "refused at delivery: "+d.Reason))
		e.log("  %s: request %d from %s refused - %s", agent, r.ID, r.Requester, d.Reason)
	}
	return true, nil
}

// headTaskBlocked is db.HeadTaskBlocked.
func (e *Env) headTaskBlocked(q db.Q, agent string, head *db.Request) bool {
	return must(db.HeadTaskBlocked(q, agent, head))
}

// EffectiveHead is db.EffectiveHead: the first request past every blocked head.
func (e *Env) effectiveHead(q db.Q, agent string) *db.Request {
	return must(db.EffectiveHead(q, agent))
}

// effectiveHeadOrMarked is EffectiveHead, or with none the oldest send_now_pending row (a say is never a head, but is still the one thing waiting).
func (e *Env) effectiveHeadOrMarked(q db.Q, agent string) *db.Request {
	if h := e.effectiveHead(q, agent); h != nil {
		return h
	}
	if rows := must(db.SendNowPending(q, agent)); len(rows) > 0 {
		return rows[0]
	}
	return nil
}

// EffectiveTaskHead is db.EffectiveTaskHead: the first task delivery past every blocked one.
func (e *Env) effectiveTaskHead(q db.Q, agent string) *db.Request {
	return must(db.EffectiveTaskHead(q, agent))
}

// holdBack says once per reason why head is not typed at the agent yet; always false, the delivery's answer.
func (e *Env) holdBack(agent string, head *db.Request, why string) bool {
	e.NoteHold(agent, why, false)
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
		if r.Kind.String == "task" && r.EdgeOK.Int64 != 0 && r.ID != head.ID && !r.DeliveredAt.Valid && !e.headTaskBlocked(q, agent, r) {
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
	if ok, err := e.EnforceEdges(q, agent); !ok || err != nil {
		return false, err
	}
	head := e.effectiveTaskHead(q, agent)
	if head == nil {
		e.forgetHeld(agent)
		return false, nil
	}
	changed := e.sessionChanged(q, agent)
	headDue := must(db.Cursor(q, "notify:"+agent)) != head.ID || changed
	if headDue && must(db.ToldAhead(q, agent, head.ID)) && !changed {
		// Told already, out of turn, to the session that is running; becoming the head is not news.
		check(db.SetCursor(q, "notify:"+agent, head.ID))
		headDue = false
	}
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
	if why := e.handingOff(q, agent, batchOps(batch)...); why != "" {
		return e.holdBack(agent, head, why), nil
	}
	if e.FreshHeld != nil && must(e.FreshHeld(q, agent, head.ID)) {
		return e.holdBack(agent, head, "held for the fresh session that starts before it"), nil
	}
	// Only a structured or peer session takes a write; nothing is typed at a terminal.
	if !e.structuredAgent(agent) || !e.Agents.Live(agent) {
		return e.holdBack(agent, head, "no live session"), nil
	}
	// The founder's pause holds every task but those that pass it (db.PassesPause), mid-turn too: told, it is new work. Only those are
	// told, and the gate's word for the pause does not hold them; the gate says the pause before the machine, so they skip its CPU
	// limit too, as a person's message does.
	paused := ""
	if e.Paused != nil {
		paused = e.Paused()
	}
	if paused != "" {
		var going []*db.Request
		for _, r := range batch {
			if must(db.PassesPause(q, r)) {
				going = append(going, r)
			}
		}
		if len(going) == 0 {
			return e.holdBack(agent, head, paused), nil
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
	if e.LoadHeld != nil && !e.midTurn(agent) {
		if why := e.LoadHeld(agent); why != "" && why != paused {
			return e.holdBack(agent, head, why), nil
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
