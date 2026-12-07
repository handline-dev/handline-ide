package tick

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// agentTurn is one agent's turn in a tick as its steps pass it on: the row and state as the last step left them, and the reading the
// turn is judged on.
type agentTurn struct {
	agent        string
	now          int64
	actions      *[]string
	afterHandoff bool

	row      *db.AgentState
	state    string
	reading  *AccountReading
	st       Status
	ctxLimit int
	atWall   *Limit
	openIdle bool
	// wokeNow: an agent whose closed session was restored in this tick is judged on the next one: st was read before the wake, and a
	// closed agent's snapshot is stale by construction.
	wokeNow bool
}

func (a *agentTurn) act(format string, args ...any) {
	*a.actions = append(*a.actions, fmt.Sprintf(format, args...))
}

func (t *Tick) reread(a *agentTurn) {
	a.row = must(db.GetAgentState(t.Q, a.agent))
}

// supervise is Supervise; afterHandoff is the second pass, run right after this tick handed the agent off: it wakes the agent and judges
// no trigger, as its reading is the old session's.
func (t *Tick) supervise(agent string, now int64, actions *[]string, afterHandoff bool) {
	t.init()
	a := &agentTurn{agent: agent, now: now, actions: actions, afterHandoff: afterHandoff}
	if !t.superviseable(a) || !t.readUsage(a) {
		return
	}
	if !t.wakeDue(a) {
		return
	}
	t.startOrWakeForWork(a)
	if !t.deliverWhileIdle(a) {
		return
	}
	t.idleUpkeep(a)
	t.Usage.Settle(t.Q, agent)
	if !t.unparkRecovered(a) {
		return
	}
	if a.state == states.Parked || a.state == states.Throttled || a.state == states.Degraded {
		return // waiting on wake_at, already handled above
	}
	t.judgeTriggers(a)
}

// superviseable reads the agent's row and does what goes before anything is decided for it; false when the turn ends there.
func (t *Tick) superviseable(a *agentTurn) bool {
	q, agent := t.Q, a.agent
	a.row = must(db.GetAgentState(q, agent))
	a.state = states.Idle
	if a.row != nil {
		a.state = a.row.State
	}
	if a.state == states.Stalled {
		t.personUnstalled(q, agent, a.actions) // only a person clears this; the next tick starts it
		return false
	}
	if !states.Evaluated[a.state] {
		return false
	}
	// An agent mid-handoff is excluded from trigger evaluation (8.9).
	if h := must(db.InFlightFor(q, agent)); h != nil {
		return false
	}
	// A clear held off by background work is settled before anything else is done for the agent.
	if t.Handoff.SettleOwedClear(q, agent) {
		return false
	}
	// A person's move kept for the turn's end goes before the work that would start another turn.
	if t.Handoff.RunPendingMove(q, agent) {
		return false
	}
	// Whatever a message could not type at once gets one more try every tick, RUNNING included.
	t.Messaging.LandingSweep(q, agent)
	t.Messaging.TellUndelivered(q, agent)
	t.Messaging.DeliverPending(q, agent)
	return true
}

// readUsage reads the live reading this tick judges the agent against, not the account a resume would use; false when its login expired.
func (t *Tick) readUsage(a *agentTurn) bool {
	a.reading = t.confirmedReading(a.agent, t.accountReading(a.agent))
	acct := ""
	if a.reading != nil {
		acct = a.reading.Account
	}
	if t.loginExpired(a.agent, a.row, acct, a.actions) {
		return false
	}
	a.st = t.Usage.ReadForAgent(a.agent, acct)
	a.ctxLimit = t.Usage.ContextLimit(a.agent, a.st.ModelID)
	return true
}

// wakeDue wakes anything whose deadline has come due, whatever its state; false when the turn ends there.
func (t *Tick) wakeDue(a *agentTurn) bool {
	q, agent, row, state := t.Q, a.agent, a.row, a.state
	if !wakeAtReached(row, state, a.now) {
		return true
	}
	// The streak is NOT cleared here: waking is the normal end of every park. It is cleared by a handoff that actually succeeds.
	restored := closedAt(row)
	if restored {
		// A closed agent's edges are enforced by nothing else.
		check(t.Delivery.EnforceEdges(q, agent))
	}
	var woke bool
	var why string
	if restored && !t.wakeWanted(q, agent, row) {
		// The deadline is spent and nothing came for it: a closed session is not resumed to be told nothing. It stays closed, and
		// what arrives next is what wakes it.
		woke, restored = false, false
	} else {
		woke, why = t.Lifecycle.WakeAgent(q, agent)
		if restored && woke {
			t.Delivery.NoteFailure(agent, "")
		}
	}
	if restored && !woke {
		t.Delivery.NoteFailure(agent, "could not be woken - "+why)
		// For an agent whose session was closed, the deadline is the only thing that makes the wake due again: clearing it on a wake
		// that did not work is how a park slept through every later tick.
		t.logf("  %s: stays %s, still due - %s", agent, state, why)
		return false
	}
	// The prompt has been sent by now, so the agent may already have answered it: only write QUEUED if nothing has claimed it since.
	if fresh := must(db.GetAgentState(q, agent)); fresh != nil && fresh.State != state {
		return false
	}
	newState := must(QueuedOrIdle(q, agent, "wake_at reached"))
	whyWord := "nothing queued"
	if newState == states.Queued {
		whyWord = "window rolled over"
	}
	a.act("%s: %s -> %s (%s)", agent, state, newState, whyWord)
	t.logf("  %s: %s -> %s (%s)", agent, state, newState, whyWord)
	a.state = newState
	t.reread(a)
	a.wokeNow = a.wokeNow || restored
	return true
}

func wakeAtReached(row *db.AgentState, state string, now int64) bool {
	return row != nil && row.WakeAt.Valid && row.WakeAt.Int64 != 0 && row.WakeAt.Int64 <= now &&
		(state == states.Parked || state == states.Throttled || state == states.Degraded)
}

// wakeWanted is whether a closed session whose deadline came is resumed: it can be, and something waits for it.
func (t *Tick) wakeWanted(q db.Q, agent string, row *db.AgentState) bool {
	return (t.Host.SessionAlive(agent) || t.Lifecycle.ResumableWithoutTerminal(row)) && t.Lifecycle.WaitingFor(q, agent)
}

// startOrWakeForWork starts or wakes an agent that has work and no session to do it in.
func (t *Tick) startOrWakeForWork(a *agentTurn) {
	q, agent := t.Q, a.agent
	// An agent with nowhere to run cannot be given work by anyone but a human, which is what sends an agent looking for a subagent that
	// dies with its session. The one fact the daemon needs is which repository: its workspace's folder. An answer counts as work here.
	need := t.Lifecycle.StartOrWakeNeeded(q, agent, a.row)
	if need == nil && !t.Lifecycle.WaitingFor(q, agent) {
		t.Lifecycle.ForgetLoadHold(agent) // the work a load hold was timing went away
	}
	if need != nil && need.Kind == "start" {
		said := t.Lifecycle.StartForWork(q, agent)
		*a.actions = append(*a.actions, said)
		t.reread(a)
		if t.Host.SessionAlive(agent) {
			t.Delivery.NoteFailure(agent, "")
			delete(t.said, agent)
		} else {
			t.Delivery.NoteFailure(agent, "could not be started - "+said)
			// Once per reason: the tick comes round every few seconds and a refusal can last for hours.
			if t.said[agent] != said {
				t.said[agent] = said
				t.logf("  %s: %s and could not be started - %s", agent, need.What, said)
			}
		}
	}

	// A closed session cannot read its own inbox, so the arrival of work is what has to bring it back. Not one started a moment ago: that
	// terminal is a fresh session booting.
	if need != nil && need.Kind == "wake" {
		t.wakeForWork(a, need.What)
	}
}

// wakeForWork wakes a closed session for the work that arrived.
func (t *Tick) wakeForWork(a *agentTurn, what string) {
	q, agent := t.Q, a.agent
	ok, why := t.Lifecycle.WakeAgent(q, agent)
	if ok {
		t.Delivery.NoteFailure(agent, "")
		a.act("%s: woken for %s", agent, what)
	} else {
		t.Delivery.NoteFailure(agent, "could not be woken - "+why)
		a.act("%s: could not wake - %s", agent, why)
		// Said out loud, because this is the tick doing nothing about something that is waiting - and once, because two of these
		// reasons last for hours.
		if t.said[agent] != why {
			t.said[agent] = why
			t.logf("  %s: %s and could not be woken - %s", agent, what, why)
		}
	}
	if ok {
		delete(t.said, agent)
		t.reread(a)
		a.wokeNow = true
	}
}

// deliverWhileIdle delivers the work that has arrived, after an early move when one is due; false when that move ends the turn.
func (t *Tick) deliverWhileIdle(a *agentTurn) bool {
	q, agent, now := t.Q, a.agent, a.now
	// Work that has arrived is delivered before anything else is decided. An agent woken in this tick is told on the next one. An agent
	// whose turn ended on the usage limit cannot run one: sending work to it would start a turn that fails at once.
	t.Delivery.TrackBackgroundWork(q, agent, a.row)
	t.reread(a)
	a.atWall = t.Usage.AtLimit(q, agent)
	a.openIdle = a.state != states.Running && a.state != states.Handoff && !a.wokeNow && a.atWall == nil && !closedAt(a.row)
	// Short of the wall, an idle agent with work waiting is handed off to an account with room before that work starts a turn; while
	// that handoff waits for its note the work waits too, and the trigger below carries it on.
	if a.openIdle && !t.earlyMove(a) {
		return false
	}
	if a.openIdle {
		closed := t.Lifecycle.ColdBeforeSend(q, agent, a.row, now, a.st)
		if closed != nil && *closed {
			a.act("%s: cache expired; session closed, the wake delivers", agent)
			t.reread(a)
		}
		if closed == nil {
			// A task told past an idle head starts a turn: the nudge about that head waits.
			if !t.Delivery.DeliverQueued(q, agent) {
				t.Delivery.NudgeForgottenResolve(q, agent, a.row, now)
			}
		}
	}
	return true
}

// earlyMove hands an idle agent with work waiting off to an account with room, when the early trigger fires; false when the agent is
// waiting on that handoff or moved, which ends the turn.
func (t *Tick) earlyMove(a *agentTurn) bool {
	q, agent, now := t.Q, a.agent, a.now
	if kind, _, kept := must3(db.NoteWaitKept(q, agent, now)); kept && kind == states.EarlyUsageTrigger {
		a.openIdle = false
		return true
	}
	early, dest := t.earlyTrigger(agent, a.reading, a.st)
	if !early.Fired {
		return true
	}
	t.handOff(agent, early, dest, a.actions)
	// A handoff that did nothing (too soon after the last) leaves the agent as it was, and its work is delivered.
	_, _, waits := must3(db.NoteWaitKept(q, agent, now))
	after := states.Idle
	if fresh := must(db.GetAgentState(q, agent)); fresh != nil {
		after = fresh.State
	}
	return !waits && after == a.state
}

// idleUpkeep is what an idle session is due: its note at the cache edge, a fold, a close, and a close for memory.
func (t *Tick) idleUpkeep(a *agentTurn) {
	q, agent, now, st := t.Q, a.agent, a.now, a.st
	// An open session that has sat idle until its prompt cache is nearly spent is asked once to write its handoff note; the cost pilot
	// takes this over for an agent that has turned it on.
	if a.openIdle {
		if t.Cost.RenewalOn(t, agent) {
			t.Cost.Renew(t, agent, a.row, now, st)
		} else {
			t.Handoff.NoteAtCacheEdge(q, agent, now, st)
		}
	}

	// Pilot: an idle session over its fold size, between tasks, is closed fresh, after the note.
	if a.openIdle && t.Cost.FoldDue(t, agent, a.row, now, st) && !t.Handoff.NoteHold(q, agent, now) {
		ok, why := t.Cost.Fold(t, agent, now, st)
		if ok {
			a.act("%s: folded while idle", agent)
			t.reread(a)
		} else if t.saidClose[agent] != why {
			t.saidClose[agent] = why
			t.logf("  %s: idle over its fold size but not folded - %s", agent, why)
		}
	}

	// Memory is the scarce resource on one laptop running a team, and an idle session spends it while earning nothing. Closing it clears
	// nothing, and waking it resumes the same session.
	if a.atWall == nil && t.Lifecycle.ShouldClose(q, agent, a.state, a.row, now, st) && !t.Handoff.NoteHold(q, agent, now) &&
		compactAsked(q, agent) == "" {
		ok, why := t.Lifecycle.CloseAgent(q, agent, st)
		if ok {
			a.act("%s: session closed while idle", agent)
			t.reread(a)
			if t.Memory != nil {
				t.Memory.Acted() // what this close gives back shows in a later reading: none is closed for memory before it
				t.memOver = false
			}
		} else if t.saidClose[agent] != why {
			// Once per reason: a refusal that leaves no close_failed behind comes round every tick.
			t.saidClose[agent] = why
			t.logf("  %s: idle but not closed - %s", agent, why)
		}
	}
	// Over the founder's cap on the agents' memory, a session that may close is noted; the longest idle of them closes after every agent.
	if t.memOver && a.atWall == nil && !closedAt(a.row) && !t.Handoff.NoteHold(q, agent, now) && compactAsked(q, agent) == "" {
		t.noteForMemory(q, agent, a.state, a.row, now, st)
	}
}

// unparkRecovered un-parks a usage park - PARKED only, and only when the handoff that put it there named a usage trigger - the moment
// that same reading, evaluated the way the park itself was, no longer fires. Never on an assumed or unknown account: a guess is not
// evidence enough to wake this agent into. False when the agent moved off its account, which ends the turn.
func (t *Tick) unparkRecovered(a *agentTurn) bool {
	q, agent, st := t.Q, a.agent, a.st
	if a.wokeNow || closedAt(a.row) || a.state != states.Parked || a.reading == nil || a.reading.Source == "assumed" ||
		!t.Host.SessionAlive(agent) {
		return true
	}
	last := must(db.LastHandoffTrigger(q, agent))
	verdict := Evaluate(st.ShortTrusted, st.TrustedCtxUsed, st.LongTrusted, a.ctxLimit)
	movable := last != "" && t.Handoff.Movable(last)
	// Still at the wall here, but another account may have rolled over or freed a slot since the park: if the work is worth a cold
	// start, move now rather than wait out this account's own window.
	if movable && verdict.Fired && t.Handoff.Movable(verdict.Kind) {
		if dest, _ := t.Handoff.MovePlan(q, agent, verdict.Kind); dest != "" {
			if t.Handoff.MoveToRoom(q, agent, verdict) {
				a.act("%s: moved off a parked account", agent)
				return false
			}
		}
	}
	if movable && !verdict.Fired {
		newState := must(QueuedOrIdle(q, agent, "usage recovered"))
		a.act("%s: %s -> %s (usage recovered)", agent, a.state, newState)
		t.logf("  %s: %s -> %s (usage recovered)", agent, a.state, newState)
		t.reread(a)
		a.state = newState
		a.wokeNow = true
	}
	return true
}

// judgeTriggers fires the handoff the agent's reading calls for, if any.
func (t *Tick) judgeTriggers(a *agentTurn) {
	q, agent, now, st := t.Q, a.agent, a.now, a.st
	// What sits at the other end of a closed agent is a shell prompt, and a handoff document is full of backticks. An agent woken in
	// this tick is judged on the next one: st was read before the wake and a closed agent's snapshot is stale by construction.
	if !t.Lifecycle.TriggersApply(a.row) && must(db.CompactDueSince(q, agent)) != 0 {
		check(db.ClearDeferred(q, agent)) // a closed session has no turn to hold anything from
	}
	if a.wokeNow || a.afterHandoff || !t.Lifecycle.TriggersApply(a.row) {
		return
	}

	// trusted_* is nil only when we genuinely do not know. Unknown is not a wall, so it does not fire; a quiet window reads as 0.
	trig := Evaluate(st.ShortTrusted, st.TrustedCtxUsed, st.LongTrusted, a.ctxLimit)
	in := triggerInput{Eval: trig, AtWall: a.atWall}
	in.EvalMovable = a.atWall != nil && trig.Fired && t.Handoff.Movable(trig.Kind)
	if _, _, kept := must3(db.NoteWaitKept(q, agent, now)); !kept {
		in.CompactBy = compactAsked(q, agent) // a note already awaited goes on as its own kind, and its handoff spends the ask
	}
	in.FreshDue = a.atWall == nil && !trig.Fired && FreshDue(q, t.Config, agent, a.row)
	trig = chooseTrigger(in)
	// Asking whether the note's turn is over asks the agent for the note when it was not asked yet: only when nothing else fired.
	if kind, _, kept := must3(db.NoteWaitKept(q, agent, now)); kept && !trig.Fired {
		in.NoteKind, in.NoteKept = kind, true
		in.NoteHeld = t.Handoff.NoteHold(q, agent, now)
		trig = chooseTrigger(in)
	}
	if !trig.Fired && !in.NoteKept {
		check(db.ClearSavingSwitch(q, agent)) // the wall it was saving for is gone
	}
	if !trig.Fired && (must(db.Cursor(q, "handoff_deferred:"+agent)) != 0 || must(db.CompactDueSince(q, agent)) != 0) {
		check(db.ClearDeferred(q, agent)) // a trigger deferred behind a turn that no longer fires holds nothing
	}
	if trig.Fired && trig == in.Eval && trig.Kind == "context" && in.CompactBy == "" && !in.NoteKept && t.Handoff.CompactWaits(q, agent) {
		return
	}
	dest := ""
	if trig.Fired && trig.Kind == states.EarlyUsageTrigger {
		// The note is in: the account it moves to is picked again, still under the setting, or it stays and its work is delivered.
		var early Trigger
		if early, dest = t.earlyTrigger(agent, a.reading, st); !early.Fired {
			check(db.ClearNoteWait(q, agent))
			t.logf("  %s: early move no longer due - staying", agent)
			return
		}
	}
	if trig.Fired {
		t.handOff(agent, trig, dest, a.actions)
	}
}
