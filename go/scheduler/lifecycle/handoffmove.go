package lifecycle

import (
	"encoding/json"
	"fmt"
	"maps"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/scheduler/staymove"
)

// The triggers a move answers: the two walls, a person's order, a login that expired, a subscription that ended, and
// a pause.
const (
	LoginTrigger  = "login"
	EndedTrigger  = "ended"
	PausedTrigger = "paused"
	// CreditsTrigger is an account that refused the agent's model for want of usage credits.
	CreditsTrigger = "credits"
)

// MovableTrigger is whether a trigger of this kind may be answered by a move to another account: a usage wall, a person's order,
// a login that expired, a subscription that ended or a pause.
func MovableTrigger(kind string) bool {
	return kind == "usage" || kind == "usage_7d" || kind == states.EarlyUsageTrigger || kind == "forced" || kind == LoginTrigger ||
		kind == EndedTrigger || kind == PausedTrigger || kind == CreditsTrigger
}

// outTrigger is a move off an account that cannot be used: no stay-or-move weighing and no minimum interval between handoffs.
func outTrigger(kind string) bool {
	return kind == LoginTrigger || kind == EndedTrigger || kind == PausedTrigger || kind == CreditsTrigger
}

// failedTrigger is an account whose turn has already failed: nothing to wait for and no note to ask, since no turn can run there.
func failedTrigger(kind string) bool { return kind == LoginTrigger || kind == CreditsTrigger }

// keepsConversation is a handoff whose next session resumes the conversation, wherever it starts: one cut off by its account, not by
// its context.
func keepsConversation(kind string) bool { return usageTrigger(kind) || kind == CreditsTrigger }

func usageTrigger(kind string) bool { return kind == "usage" || kind == "usage_7d" }

// wallTrigger is a usage wall or the early move ahead of one.
func wallTrigger(kind string) bool { return usageTrigger(kind) || kind == states.EarlyUsageTrigger }

// parkReason is why a handoff of kind parks its agent: by hand first, then a short retry is the move waiting, then a usage wall.
func parkReason(kind string, shortRetry bool) verdict.ParkReason {
	switch {
	case kind == states.ByHandMark:
		return verdict.ParkByHand
	case shortRetry:
		return verdict.ParkMoving
	case usageTrigger(kind):
		return verdict.ParkWall
	}
	return verdict.ParkNone
}

// HandoffTrigger is why a handoff happens: its kind and the sentence for it. NoteWritten is whether the agent's note was in when it began.
type HandoffTrigger struct {
	Kind, Reason string
	By           string
	NoteWritten  bool
}

// Windows are an account's two windows as the move reads them.
type Windows struct {
	ShortReset, LongReset int64
	ShortS                float64 // the shortest window's length in seconds
}

// MoveEnv is what a handoff and a move read beyond the lifecycle: usage, the note, and the policy's pure functions.
type MoveEnv struct {
	// Reading is which account the agent's usage is landing on and how that is known ("recorded", "reported" or "assumed").
	Reading func(q db.Q, agent string) (account, source string, ok bool)
	Windows func(acct, agent string) Windows
	// ColdStartPct is the median share of the short window a fresh session's first turn has cost lately, nil when too few were measured.
	ColdStartPct func(q db.Q) *float64
	// AtLimit is when the agent's last turn ended on a usage limit, ok false when it did not.
	AtLimit func(q db.Q, agent string) (at int64, ok bool)
	// NoteHold is whether the handoff note holds a move of this trigger kind: the ask is out and the note not yet in.
	NoteHold func(q db.Q, agent, kind string, now int64) bool
	// NoteWritten is whether the agent wrote its handoff note for this stretch; nil for never.
	NoteWritten func(agent string) bool
	// LimitDialogOpen is whether the usage-limit dialog is on the agent's screen: the turn behind it is over, whatever the session says.
	LimitDialogOpen func(agent string) bool
	// BackgroundWork is what the agent's session still runs behind its prompt.
	BackgroundWork func(q db.Q, agent string) Background
	// ContextUse is the context used and its limit, used < 0 when unknown.
	ContextUse    func(q db.Q, agent string) (used, limit int)
	MeasureForget func(q db.Q, agent string)
	// StayOrMove is staymove.Decide, and WakeAfter tick.WakeAfter: the policy's pure functions, passed in so a test can fix them.
	StayOrMove func(s staymove.Situation) (move bool, why string)
	WakeAfter  func(kind string, shortReset, longReset, now int64) int64
	// WriteModel writes the agent's model as setting.set does, by who (settingsreg.WriteField), and gives what puts back the model,
	// tool, effort and pin it ran with: a person's move to another tool's account, as the move runs; why refuses a model the roster does
	// not take. nil writes none, and a move that names a model is refused.
	WriteModel func(q db.Q, agent, model, by string) (undo func() error, why string, err error)
}

// Background is the work a session still runs behind its prompt: Words names each job as a person reads it, Lines as it was started.
// Words "" is none.
type Background struct{ Words, Lines string }

// BackgroundWaits begins a saving switch's waits when its move waits on the agent's background work.
const BackgroundWaits = "background: "

// MovedPastBackgroundKind is the event of a move a person made now, past the background work it waited on: the jobs and how long it waited.
const MovedPastBackgroundKind = "move_past_background"

// Mover is the handoff, the move to another account and the clear that is owed. When each happens is its caller's; how is
// not: nothing is typed, a close is proven by the process group (a terminal's by its pane and the session's pid), and a cleared context is
// a closed session whose next start is fresh from the record.
type Mover struct {
	M *Manager
	E MoveEnv
	// reads, when set, answers what a plan asks of the launcher in place of M.Launch (Reading).
	reads Launch
}

// Reading is the mover for a read that asks about many agents in a row (the agent views' pass): the same plans, asked of launch (a
// Launcher.Reading), so the usage loads are read once for all of them. It is not for moving anything.
func (v *Mover) Reading(launch *Launcher) *Mover {
	return &Mover{M: v.M, E: v.E, reads: LaunchPort{L: launch}}
}

// launch is what a plan asks the accounts through.
func (v *Mover) launch() Launch {
	if v.reads != nil {
		return v.reads
	}
	return v.M.Launch
}

func (v *Mover) log(f string, a ...any) { v.M.Log(f, a...) }

// lastLeft is the account the agent's last move took it off, "" when it never moved.
func lastLeft(q db.Q, agent string) string {
	var payload string
	if err := q.QueryRow("SELECT payload FROM events WHERE agent = ? AND kind = 'moved_account' ORDER BY id DESC LIMIT 1", agent).Scan(&payload); err != nil {
		return ""
	}
	var p struct {
		From string `json:"from"`
	}
	if json.Unmarshal([]byte(payload), &p) != nil {
		return ""
	}
	return p.From
}

// MovePlan is an agent at the wall: stay, or move and where to. (destination, why). Stay when nothing waits for it (a wake, starting, is
// itself the work) or its own account resets before a cold start would pay back and within the prompt cache's life, past which a resume
// pays for its context in full anyway; otherwise the room test the closed-agent wake already uses (Launcher.Place),
// never back to the account it just left before that resets, so one wall is one move.
func (v *Mover) MovePlan(agent, kind string, starting bool) (dest, why string, err error) {
	defer catch(&err)
	dest, why = v.plan(agent, kind, starting)
	return dest, why, nil
}

// plan is MovePlan without the catch.
func (v *Mover) plan(agent, kind string, starting bool) (dest, why string) {
	m := v.M
	here, _, ok := v.E.Reading(m.Q, agent)
	if !ok || here == "" {
		return "", "no account is recorded for it"
	}
	now := m.now()
	w := v.E.Windows(here, agent)
	reset := w.ShortReset
	if kind == "usage_7d" {
		reset = w.LongReset
	}
	var resetIn *float64
	if reset != 0 {
		d := float64(max(0, reset-now))
		resetIn = &d
	}
	if !outTrigger(kind) && v.launch().ManualSplit(agent) {
		if v.launch().HeldByVendor(agent) {
			return "", "its vendor's terms keep it on " + m.name(here) + " - it waits there for its reset"
		}
		return "", "account_split is manual - it waits on " + m.name(here) + " for its reset"
	}
	work := starting || len(must(db.QueuedFor(m.Q, agent))) > 0
	if !outTrigger(kind) {
		s := staymove.Situation{WorkWaiting: work, ResetInS: resetIn, ColdStartPct: v.E.ColdStartPct(m.Q), WindowS: w.ShortS,
			CacheLifeS: states.PromptCacheS}
		if end, ok := must2(db.LastEventOfTS(m.Q, agent, []string{"Stop", "StopFailure"})); ok {
			ago := float64(now - end)
			s.TurnEndedS = &ago
		}
		if move, why := v.E.StayOrMove(s); !move {
			return "", why
		}
	}
	// A usage move goes only where the agent fits; with none an early move stays and a walled agent waits for its reset, at most the
	// soonest 5-hour reset. A move off an account it cannot run on takes the most room.
	dest, why = v.place(agent, kind, v.moveExclude(agent, here))
	if dest == "" {
		return "", why
	}
	if dest == here {
		return "", m.name(here) + " is still the place for it"
	}
	return dest, "it has room"
}

// place is where a move of kind goes: a usage move only where the agent fits, a move off an account it cannot run on where Place says.
func (v *Mover) place(agent, kind string, exclude map[string]string) (string, string) {
	if outTrigger(kind) {
		return v.launch().Place(agent, exclude, ForTheDaemon)
	}
	return v.launch().PlaceFit(agent, exclude)
}

// moveExclude is the accounts a move never goes to: the one it just left, until that resets. The one it is on is left to canTake.
func (v *Mover) moveExclude(agent, here string) map[string]string {
	m := v.M
	exclude := map[string]string{}
	if left := lastLeft(m.Q, agent); left != "" && left != here {
		if r := v.E.Windows(left, agent).ShortReset; r > m.now() {
			exclude[left] = "the account it just left, until it resets"
		}
	}
	return exclude
}

// closePlan is the account a close of kind moves the agent to, and why: dest held to the room test when one is given, else MovePlan's pick.
func (v *Mover) closePlan(agent, kind, dest string) (string, string) {
	if dest != "" {
		return v.forcedPlan(agent, dest, "") // a model a move names is written before its close
	}
	const starting = false // a close starts nothing
	return v.plan(agent, kind, starting)
}

// forcedPlan holds a person's chosen destination to the same room test.
func (v *Mover) forcedPlan(agent, dest, model string) (string, string) {
	m := v.M
	if can := m.Launch.CanChooseModel(agent, dest, model); !can.OK {
		return "", m.name(dest) + " " + can.Why
	}
	return dest, "it has room"
}

// closeFor ends the session for a handoff of kind. At a wall the conversation is kept while it is small enough to read again (carried), when
// the next start is on this same account after its reset: it resumes it and is told to carry on. A move to another account (closeToMove) never
// keeps it, since the prompt cache is per account and a resume there reads it all cold: the next session starts from the handoff. Any other
// handoff closes it with no resume id: a cleared context is a session that is not resumed. Close errors while any
// process of the group lives, and that is the proof.
// closeMode is whether a close is for a move to another account.
type closeMode bool

const (
	closeInPlace closeMode = false
	closeToMove  closeMode = true
)

func (v *Mover) closeFor(agent, kind string, mode closeMode) (bool, string) {
	m := v.M
	here := m.Agents.CurrentAccount(m.Q, agent)
	st := m.Status.ReadForAgent(agent, here)
	if mode == closeToMove || !keepsConversation(kind) || st.SessionID == "" || m.carried(agent, st.SessionID) == "" {
		ok, why := m.endSession(agent, "", st, nil)
		if ok {
			m.afterFreshClose(agent)
		}
		return ok, why
	}
	ok, why := m.endSession(agent, st.SessionID, st, nil)
	if row := must(db.GetAgentState(m.Q, agent)); ok && row.Closed() {
		check(db.SetCursor(m.Q, wallCutKey(agent), row.ClosedAt.Int64))
		m.Handoff.ClearNote(m.Q, agent)
	}
	if !ok { // one that outlives its terminal starts fresh from its record once it ends: that is what its wake is owed for
		check(db.SetMeta(m.Q, orphanResumeKey(agent), ""))
	}
	return ok, why
}

// wallCutKey marks an agent whose session a wall closed with its conversation kept (closeFor): the mark is that close's closed_at.
func wallCutKey(agent string) string { return "wall_cut:" + agent }

// wallCut is whether the agent is still closed by the wall close that kept its conversation: closed then, with the session to resume.
// A later close, a session up again (closed_at cleared) or a resume id forgotten ends it, whichever path did it.
func (m *Manager) wallCut(agent string, row *db.AgentState) bool {
	at := must(db.Cursor(m.Q, wallCutKey(agent)))
	return at != 0 && row != nil && row.ResumeSession.String != "" && row.ClosedAt.Int64 == at
}

// moveToRoom puts the agent's next session on an account that has room. (moved, retrySoon); retrySoon is meaningful only when not moved:
// a destination existed, so what stopped the move is about this session now and not about the accounts. An account whose launch was refused
// is left out and the next tried at once. Any other failed start says nothing against the account, and may yet come up: another launch now
// could make a second session, so it waits for the retry. A person's chosen dest has no next.
func (v *Mover) moveToRoom(agent string, t HandoffTrigger, dest string, terminalHeld bool) (moved, retrySoon bool) {
	m := v.M
	if !MovableTrigger(t.Kind) {
		return false, false
	}
	here := m.Agents.CurrentAccount(m.Q, agent)
	there, why := v.closePlan(agent, t.Kind, dest)
	if there == "" {
		v.log("  %s: staying on %s - %s", agent, here, why)
		return false, false
	}
	if !m.sessionAlive(agent) {
		return false, true
	}
	if !terminalHeld {
		release, mine := m.Typing.TakeTerminal(agent)
		if !mine {
			return false, true
		}
		defer release()
	}
	waited := must(db.GetSwitch(m.Q, agent))
	m.noteSwitch(agent, t.Kind, here, there, db.SwitchSwitching)
	running := v.E.BackgroundWork(m.Q, agent).Lines // the close stops it; the next session is told
	if ok, why := v.closeFor(agent, t.Kind, closeToMove); !ok {
		v.log("  %s: staying on %s - %s", agent, here, why)
		if waited != nil && waited.Phase == db.SwitchWaiting { // the tick's try off a parked account: the wait goes on
			check(db.SetSwitch(m.Q, *waited))
			m.refreshView(agent)
		}
		return false, true
	}
	failed := map[string]string{}
	for {
		refusedBefore, _ := must2(db.LastEventID(m.Q, agent, LaunchRefusedKind))
		ok, wakeWhy := v.land(agent, t, here, there, why, running, false)
		if ok {
			return true, false
		}
		v.log("  %s: closed on %s but could not start on %s: %s", agent, here, there, textsafe.Cut(wakeWhy, 120))
		refused, _ := must2(db.LastEventID(m.Q, agent, LaunchRefusedKind))
		if dest != "" || refused <= refusedBefore || must(db.GetAgentState(m.Q, agent)).State == states.Stalled {
			return false, true
		}
		failed[there] = wakeWhy
		exclude := v.moveExclude(agent, here)
		maps.Copy(exclude, failed)
		if there, _ = v.place(agent, t.Kind, exclude); there == "" || there == here {
			return false, true
		}
	}
}

// land starts the next session of an agent whose last one has closed on there, and records the move. False when nothing started: the row
// still says closed, and parking it with a deadline is what brings a closed agent back. stopped is the background work the close ended, ""
// for none. pastFit is a person's choice past the room test.
func (v *Mover) land(agent string, t HandoffTrigger, here, there, why, stopped string, pastFit bool) (bool, string) {
	m := v.M
	mark := must(db.EventMark(m.Q))
	observed := must(db.GetAgentState(m.Q, agent))
	// HANDOFF protects the session that just ended; it comes off before the wake so the new session's own first turn can set RUNNING.
	if !must(sessionstate.MoveStartedIf(m.Q, observed, mark, fmt.Sprintf("%s %s -> %s", states.MovingMark, m.name(here), m.name(there)))) {
		return false, "the session changed before the move"
	}
	m.noteSwitch(agent, t.Kind, here, there, db.SwitchStarting)
	m.Agents.MeasureBegin(m.Q, agent, there)
	lastWake, _ := must2(db.LastEventID(m.Q, agent, "wake"))
	woke, wakeWhy := m.wakeAgent(agent, WakeOpts{MovedTo: there, Person: pastFit, Stopped: stopped})
	landed := must(db.GetAgentState(m.Q, agent))
	if !woke && landed != nil && landed.State != states.Running && landed.Closed() {
		v.E.MeasureForget(m.Q, agent)
		return false, wakeWhy
	}
	check(db.SetAccount(m.Q, agent, there, ""))
	hookRunning := !must(sessionstate.Moved(m.Q, agent, fmt.Sprintf("moved %s -> %s (%s)", m.name(here), m.name(there), t.Kind)))
	if hookRunning {
		if fresh := must(db.GetAgentState(m.Q, agent)); fresh != nil && fresh.Closed() {
			check(sessionstate.Up(m.Q, agent))
		}
		if !woke {
			check(db.ClearHandoff(m.Q, agent))
		}
	}
	reason := m.moveReason(t.Kind, here)
	if wallTrigger(t.Kind) {
		reason += m.landedWords(agent, there)
	}
	m.movedAccount(agent, here, there, t.Kind, reason, db.KV{K: "note_written", V: t.NoteWritten},
		db.KV{K: "resumed", V: woke && m.resumedSince(agent, lastWake)})
	v.log("  %s: moved %s -> %s (%s) - %s%s", agent, here, there, t.Kind, why, ifTrue(!woke && !hookRunning, " - but it was not handed its handoff: "+textsafe.Cut(wakeWhy, 80)))
	return true, ""
}

// MoveToRoom is the move for a caller that has the agent's lock already decided (the tick's un-park of a walled agent).
func (v *Mover) MoveToRoom(agent string, t HandoffTrigger) (moved bool, err error) {
	defer catch(&err)
	defer v.M.lockAgent(agent)()
	if !wallTrigger(t.Kind) || v.M.wallBusy(agent) {
		return false, nil
	}
	moved, _ = v.moveToRoom(agent, t, "", terminalFree)
	return moved, nil
}

// PerformHandoff runs the pipeline, committing each step. True when the agent ended parked cleanly or the handoff was deferred (a defer
// counts nothing against it: the trigger is a condition and fires again), false when it degraded.
func (v *Mover) PerformHandoff(agent string, t HandoffTrigger, dest string) (ok bool, err error) {
	defer catch(&err)
	defer v.M.lockAgent(agent)()
	return v.performHandoff(agent, t, dest)
}

func (v *Mover) compactAtTaskEnd(agent string) bool {
	row, _ := v.M.Roster.Read(agent) // one that cannot be read says nothing: a close must not stall on it
	cfg, _ := config.Load(v.M.Home)
	return config.CompactAtTaskEnd.For(row, cfg) == true
}

// CompactWaits is whether a context compact that is due waits for the agent's task in progress to close (compact_at_task_end). While
// it waits, a running turn holds what the daemon would type; a turn that has ended, background work behind its prompt or not, lets it
// in, since the task may wait on it. An agent with no task in progress compacts at its turn's end; one that always holds a task in
// progress waits for Claude Code's own compaction.
func (v *Mover) CompactWaits(agent string) (waits bool, err error) {
	defer catch(&err)
	m := v.M
	if !v.compactAtTaskEnd(agent) {
		return false, nil
	}
	defer m.lockAgent(agent)()
	tid := must(db.DoingTask(m.Q, agent))
	if tid == 0 || !m.sessionAlive(agent) {
		return false, nil
	}
	now := m.now()
	if m.turnRunning(agent) {
		check(db.MarkCompactDue(m.Q, agent, now, true))
		check(db.MarkDeferred(m.Q, agent, now))
		v.log("  %s: context fired - waits for its task (%d) to close; holds what arrives while its turn runs", agent, tid)
	} else {
		check(db.MarkCompactDue(m.Q, agent, now, false))
		check(db.LetDeferredIn(m.Q, agent))
	}
	return true, nil
}

// turnOverAtLimit: a turn that ended on the usage limit and has stayed quiet is over, whatever else says; one that ended on an expired
// login is over at once. Sooner than that a person or the agent may be mid-turn.
func (v *Mover) turnOverAtLimit(agent, kind string, now int64) bool {
	stoppedAt, stopped := v.E.AtLimit(v.M.Q, agent)
	return failedTrigger(kind) || (stopped && now-stoppedAt >= states.LimitSettleS) ||
		((usageTrigger(kind) || kind == "forced") && v.E.LimitDialogOpen(agent))
}

// performHandoff is PerformHandoff for a caller that holds the agent's lock.
func (v *Mover) performHandoff(agent string, t HandoffTrigger, dest string) (bool, error) {
	m := v.M
	if existing := must(sessionstate.CurrentEnd(m.Q, agent)); existing != nil {
		requested := v.handoffRequest(agent, t, "", "")
		_, outcome, err := sessionstate.AskEnd(m.Q, requested, sessionstate.EndAfterTurn, dest)
		check(err)
		if outcome == sessionstate.EndRefused {
			return false, fmt.Errorf("%s is %s", agent, states.Handoff)
		}
		v.log("  %s: already ending at step '%s'", agent, existing.Step)
		return true, nil
	}
	now := m.now()
	var last *int64
	_ = m.Q.QueryRow("SELECT MAX(updated) FROM handoff WHERE agent = ?", agent).Scan(&last)
	if last != nil && t.Kind != "forced" && !outTrigger(t.Kind) && now-*last < states.MinHandoffIntervalS {
		v.log("  %s: %s fired again %ds after the last handoff - too soon, skipping", agent, t.Kind, now-*last)
		if usageTrigger(t.Kind) && m.sessionAlive(agent) {
			v.deferredSaving(agent, t.Kind, dest, "")
		}
		return true, nil
	}
	if !m.sessionAlive(agent) {
		v.log("  %s: %s fired but no session is running - not handing off", agent, t.Kind)
		check(db.ClearDeferred(m.Q, agent))
		return true, nil
	}
	mark := must(db.EventMark(m.Q))
	observed := must(db.GetAgentState(m.Q, agent))
	settled := v.turnOverAtLimit(agent, t.Kind, now)
	busy := m.sessionBusy
	if wallTrigger(t.Kind) {
		busy = m.wallBusy // the move stops background work nothing waits on
	}
	if !settled && busy(agent) {
		if t.Kind == "forced" {
			return false, fmt.Errorf("%s: the forced move did not happen: a terminal's turn cannot be interrupted without typing", agent)
		}
		waits, logged := "the turn to end", "the turn to end"
		bg := v.E.BackgroundWork(m.Q, agent)
		onBg := bg.Words != "" && m.agentState(agent).PastTurn()
		if onBg {
			waits, logged = BackgroundWaits+bg.Words, BackgroundWaits+bg.Lines
		}
		if onBg && MovableTrigger(t.Kind) {
			v.backgroundWaitSince(agent, now) // the wait is kept from its start, for the screens and a move now
		}
		v.log("  %s: %s fired - deferring, waits for %s", agent, t.Kind, logged)
		check(db.MarkDeferred(m.Q, agent, now))
		if t.Kind == "context" || t.Kind == states.CompactAskedKind {
			check(db.MarkCompactDue(m.Q, agent, now, v.compactAtTaskEnd(agent) && m.turnRunning(agent)))
		}
		v.deferredSaving(agent, t.Kind, dest, waits)
		return true, nil
	}
	// The agent writes its own part of the record first, one turn while its cache is warm. A person's order is not held for it, and a
	// session at the wall cannot take a turn.
	if t.Kind != "forced" && !failedTrigger(t.Kind) && !settled && v.E.NoteHold(m.Q, agent, t.Kind, now) {
		v.log("  %s: %s fired - waiting for its handoff note", agent, t.Kind)
		check(db.MarkNoteWait(m.Q, agent, t.Kind, now))
		v.deferredSaving(agent, t.Kind, dest, "its handoff note")
		return true, nil
	}
	// A person's kept move names where any handoff takes the agent; one that cannot go there says so rather than vanish.
	kept := must(db.GetSwitch(m.Q, agent))
	if !kept.Pending() {
		ok, stale := v.perform(agent, t, dest, observed, mark)
		return ok || stale, nil
	}
	// A kept move to another tool's account goes with its model, written before the close that is asked of it.
	model, _ := must2(db.Meta(m.Q, db.MoveModelMeta(agent)))
	by, _ := must2(db.Meta(m.Q, moveByKey(agent)))
	restore, why := v.writeModel(agent, model, by)
	if why != "" {
		check(db.ClearSwitch(m.Q, agent))
		check(db.SetMeta(m.Q, db.MoveModelMeta(agent), ""))
		m.moveFailed(agent, kept.To, why)
		ok, stale := v.perform(agent, t, dest, observed, mark)
		return ok || stale, nil
	}
	check(db.SetMeta(m.Q, db.MoveModelMeta(agent), ""))
	ok, stale := v.perform(agent, t, kept.To, observed, mark)
	if stale {
		restore()
		check(db.SetMeta(m.Q, db.MoveModelMeta(agent), model))
		return true, nil
	}
	if landed := must(db.GetAgentState(m.Q, agent)); landed == nil || landed.Account.String != kept.To { // as moveIdle reads it
		restore()
		m.moveFailed(agent, kept.To, fmt.Sprintf("a %s handoff came first and could not take it there", t.Kind))
	}
	return ok, nil
}

// backgroundWaitSince is when the move began to wait on the background work running now: its first wait on background, or the start of
// the current stretch of work when that came later (a mark left by a session or work since ended counts for nothing).
func (v *Mover) backgroundWaitSince(agent string, now int64) int64 {
	m := v.M
	since := must(db.MarkBackgroundWait(m.Q, agent, now))
	if began, ok, err := m.Delivery.BgSince(m.Q, agent); err == nil && ok && began > since {
		since = min(began, now)
	}
	return since
}

func (v *Mover) perform(agent string, t HandoffTrigger, dest string, observed *db.AgentState, mark int64) (ok, stale bool) {
	m := v.M
	acct := m.Agents.CurrentAccount(m.Q, agent)
	st := m.Status.ReadForAgent(agent, acct)
	terminal := ""
	if observed != nil {
		terminal = observed.Terminal.String
	}
	requested := v.handoffRequest(agent, t, st.SessionID, terminal)
	end, outcome, err := sessionstate.BeginHandoffEnd(m.Q, observed, mark, requested, t.Reason, dest)
	check(err)
	if outcome != sessionstate.EndBegan {
		return false, true
	}
	check(db.ClearNoteWait(m.Q, agent))
	check(db.ClearDeferred(m.Q, agent))
	v.saving(agent, t.Kind, "")
	v.log("  %s: HANDOFF (%s) - %s", agent, t.Kind, t.Reason)

	prior := must(db.GetHandoff(m.Q, agent))
	t.NoteWritten = v.E.NoteWritten != nil && v.E.NoteWritten(agent)
	end, ok = v.captureEnd(*end)
	if end == nil {
		return false, true
	}
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return false, true
	}
	defer release()
	if !v.endStillCurrent(*end) {
		return false, true
	}
	v.archiveEnd(agent)

	moved, retrySoon := v.moveToRoom(agent, t, dest, terminalHeld)
	if moved {
		v.finishWithoutPark(*end, "", retainOutcome, nil)
		return ok, false
	}
	if landed := must(db.GetAgentState(m.Q, agent)); landed != nil && landed.State == states.Stalled {
		v.finishWithoutPark(*end, "stalled on the move", retainOutcome, nil)
		return false, false
	}
	if landed := must(db.GetAgentState(m.Q, agent)); t.Kind == "forced" && landed != nil && !landed.Closed() {
		v.finishWithoutPark(*end, "forced move did not happen", forceDegraded, func(q db.Q) error {
			if prior == "" {
				if err := db.ClearHandoff(q, agent); err != nil {
					return err
				}
			} else if err := db.SetHandoff(q, agent, prior); err != nil {
				return err
			}
			if err := db.ClearSwitch(q, agent); err != nil {
				return err
			}
			return sessionstate.HandoffEnded(q, agent, "forced move did not happen")
		})
		return false, false
	}
	if !v.endStillCurrent(*end) {
		return false, true
	}
	cleared, why := v.reclaim(agent, t.Kind)
	if !cleared && v.clearOwed(agent) != 0 {
		if v.finishWithoutPark(*end, why, retainOutcome, func(q db.Q) error {
			_, err := sessionstate.EndHandoffIf(q, agent, "clear owed: "+why)
			return err
		}) {
			v.log("  %s: handoff recorded; %s", agent, why)
		}
		return ok, false
	}
	v.park(agent, t, end, cleared, retrySoon, fromLiveHandoff)
	return ok, false
}

func (v *Mover) clearOwed(agent string) int64 { return must(db.Cursor(v.M.Q, "clear_owed:"+agent)) }

// ClearNotice is what the agent is told when its clear waits for background work.
const ClearNotice = "handline: your context is full (%s), so this session will be cleared in %s. No reply is needed. Before then: 1. Stop your background shells. Anything still running at that time is cut off. 2. If you were waiting on a result, write what was running and what is left in: hl progress \"done: ... left: ...\" - the next session starts from that note. 3. Do not start new work or new background jobs. When your background work has ended, the clear happens at once."

// reclaim returns the context: the session is closed (closeFor kind) and the park's wake starts the next one. Work the session still runs
// is cut off by the close, so it is owed: the agent is told once and the close comes when the work ends or its time is up.
func (v *Mover) reclaim(agent, kind string) (bool, string) {
	m := v.M
	if _, status, reason := m.termSessionDetail(agent); status == "" {
		m.noteNoSession(agent, reason)
		return false, "no session process; nothing to close"
	}
	running := v.E.BackgroundWork(m.Q, agent).Lines
	if running == "" {
		return v.closeNow(agent, kind)
	}
	now := m.now()
	since := v.clearOwed(agent)
	if last := must2opt(db.LastActivity(m.Q, agent)); last != 0 && now-last >= states.PromptCacheS {
		v.log("  %s: background work is running (%s) but its cache has lapsed - closing", agent, running)
		return v.closeNow(agent, kind)
	}
	owed := fmt.Sprintf("background work is running (%s); the close is owed", running)
	grace := states.BgGraceS
	if since == 0 {
		used, limit := v.E.ContextUse(m.Q, agent)
		usedText := "?"
		if used >= 0 {
			usedText = fmt.Sprint(used)
		}
		err := m.tellSession(agent, "clear_notice:"+fmt.Sprint(now), fmt.Sprintf(ClearNotice, usedText+" of "+fmt.Sprint(limit), timefmt.Ago(grace)))
		check(db.SetCursor(m.Q, "clear_owed:"+agent, now)) // owed even if the notice did not go
		v.log("  %s: background work is running (%s); told it will be cleared in %s%s", agent, running, timefmt.Ago(grace), ifTrue(err != nil, " (the notice failed)"))
		return false, owed
	}
	if now-since < grace {
		return false, owed
	}
	v.log("  %s: %s is up with background work still running (%s) - closing", agent, timefmt.Ago(grace), running)
	ok, why := v.closeNow(agent, kind)
	if ok || m.stillEnding(agent) { // a session that outlives its pane is cut off when it ends
		rec := must(db.GetHandoff(m.Q, agent))
		check(db.SetHandoff(m.Q, agent, fmt.Sprintf("%s\n\n## Cut off by the clear\nThis session was cleared with background work still running (%s); it was told %s earlier and asked to stop it. That work is gone - rerun it if it still matters.\n", rec, running, timefmt.Ago(now-since))))
	}
	return ok, why
}

func must2opt(v int64, ok bool, err error) int64 {
	if err != nil || !ok {
		return 0
	}
	return v
}

func (v *Mover) closeNow(agent, kind string) (bool, string) {
	ok, why := v.closeFor(agent, kind, closeInPlace)
	if ok {
		check(db.ClearCursor(v.M.Q, "clear_owed:"+agent))
	}
	return ok, why
}

func (v *Mover) settleEnding(agent string) bool {
	defer v.M.lockAgent(agent)()
	return v.M.SettleOrphanedClose(agent)
}

// SettleEnding is the part of SettleOwedClear a stalled agent gets too: a session that outlived its terminal is recorded closed once it
// ends.
func (v *Mover) SettleEnding(agent string) (err error) {
	defer catch(&err)
	v.settleEnding(agent)
	return nil
}

// SettleOwedClear is true while this agent's clear is owed: the close comes once its background work has ended or its time is up,
// and the agent is parked as the handoff would have. Past its time only a running turn holds it, whatever the trigger. False when nothing is owed or the session it was owed for is gone.
func (v *Mover) SettleOwedClear(agent string) (owed bool, err error) {
	defer catch(&err)
	m := v.M
	ended := v.settleEnding(agent)
	if v.clearOwed(agent) == 0 {
		return false, nil
	}
	if ended {
		// The close this clear was owed ran past the pane; it ends like the one that went at once: parked, to wake now.
		check(db.ClearCursor(m.Q, "clear_owed:"+agent))
		defer m.lockAgent(agent)()
		v.parkOwed(agent)
		return true, nil
	}
	if m.stillEnding(agent) {
		return true, nil // the close went and its session is still ending: nothing is closed twice
	}
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil || row.Closed() || !m.sessionAlive(agent) {
		check(db.ClearCursor(m.Q, "clear_owed:"+agent))
		return false, nil
	}
	defer m.lockAgent(agent)()
	kind, now := must(db.LastHandoffTrigger(m.Q, agent)), m.now()
	busy := m.sessionBusy
	switch {
	case now-v.clearOwed(agent) >= states.BgGraceS && v.turnOverAtLimit(agent, kind, now):
		busy = func(string) bool { return false }
	case now-v.clearOwed(agent) >= states.BgGraceS:
		busy = m.turnRunning
	}
	if busy(agent) {
		return true, nil
	}
	cleared, why := v.reclaim(agent, kind)
	if !cleared {
		v.log("  %s: its clear is owed and holds all it is told - %s", agent, ifTrue(why != "", why)+ifTrue(why == "", "the close did not go"))
		return true, nil
	}
	v.parkOwed(agent)
	return true, nil
}

// parkOwed parks an agent whose owed clear has closed its session.
func (v *Mover) parkOwed(agent string) {
	m := v.M
	kind := "context"
	if h := must(db.LastHandoffTrigger(m.Q, agent)); h != "" {
		kind = h
	}
	v.park(agent, HandoffTrigger{Kind: kind, Reason: "clear owed"}, nil, handoffCleared, noRetry, fromLiveHandoff)
}

// park is where a handoff that reached its close ends: parked until it may be woken. hid is "" for a close that was owed and came later.
func (v *Mover) park(agent string, t HandoffTrigger, end *sessionstate.End, cleared, retrySoon, recovery bool) {
	m := v.M
	mark := must(db.EventMark(m.Q))
	observed := must(db.GetAgentState(m.Q, agent))
	now := m.now()
	acct, source, have := v.E.Reading(m.Q, agent)
	shortRetry := !have || source == "assumed" || t.Kind == "forced" || retrySoon
	var wake int64
	var failed bool // a handoff that did not clear counts as a try of the stop, written once the park is
	switch {
	case shortRetry:
		wake = now + states.AssumedAccountRecheckS
	case usageTrigger(t.Kind) || t.Kind == states.ByHandMark:
		w := v.E.Windows(acct, agent)
		wake = v.E.WakeAfter(t.Kind, w.ShortReset, w.LongReset, now)
	default:
		// Not a wall: the context is handled by the close, but the wake is still what hands the agent its record back.
		wake = now
		failed = !cleared
	}
	label, reason := t.Kind, parkReason(t.Kind, shortRetry)
	if reason == verdict.ParkMoving {
		label = states.MovingMark
	}
	if fresh := must(db.GetAgentState(m.Q, agent)); fresh != nil {
		tries := fresh.StopTries
		if failed {
			tries++
		}
		if back := now + int64(verdict.StuckHandoff.RetryAfter(int(tries)).Seconds()); tries > 0 && back > wake {
			wake = back
			v.log("  %s: backing off %ds after %d failure(s)", agent, back-now, tries)
		}
	}
	var acctV, srcV any
	if have {
		acctV, srcV = acct, source
	}
	detail := fmt.Sprintf("%s; wakes at %s", label, timefmt.Stamp(wake, timefmt.Clock))
	if end != nil {
		finish := sessionstate.HandoffFinish{Observed: observed, HookMark: mark, Park: true, WakeAt: wake, Reason: reason, Detail: detail}
		finish.Failure = parkFailure(failed)
		finish.Work = func(q db.Q) error {
			return v.parkHandoffIn(q, agent, t.Kind, acct, reason, wake, acctV, srcV, recovery)
		}
		finished, err := sessionstate.FinishHandoffEnd(m.Q, *end, finish)
		check(err)
		if !finished {
			return
		}
		m.refreshParkedWall(agent, reason, wake)
	} else {
		check(sessionstate.HandedOff(m.Q, agent, wake, reason, detail))
		if failed {
			m.stop(agent, sessionstate.Cause{Kind: verdict.StuckHandoff, What: HandoffStall, Why: "the last a handoff that degraded"})
		}
		v.parkedSwitch(agent, t.Kind, acct, reason, wake)
		must(db.AddEvent(m.Q, agent, "park", db.KV{K: "kind", V: t.Kind}, db.KV{K: "wake_at", V: wake}, db.KV{K: "account", V: acctV}, db.KV{K: "account_source", V: srcV}))
	}
	v.log("  %s: PARKED until %s", agent, timefmt.Stamp(wake, timefmt.DateTime))
}

func parkFailure(failed bool) *sessionstate.Cause {
	if !failed {
		return nil
	}
	return &sessionstate.Cause{Kind: verdict.StuckHandoff, What: HandoffStall, Why: "the last a handoff that degraded"}
}

func (m *Manager) refreshParkedWall(agent string, reason verdict.ParkReason, wake int64) {
	if reason == verdict.ParkWall && wake > m.now() {
		m.refreshView(agent)
	}
}

func (v *Mover) parkHandoffIn(q db.Q, agent, kind, account string, reason verdict.ParkReason, wake int64, accountValue, sourceValue any, recovery bool) error {
	pending, err := db.GetSwitch(q, agent)
	if err != nil {
		return err
	}
	if !recovery || !pending.Pending() {
		if err := v.parkedSwitchIn(q, agent, kind, account, reason, wake); err != nil {
			return err
		}
	}
	_, err = db.AddEvent(q, agent, "park", db.KV{K: "kind", V: kind}, db.KV{K: "wake_at", V: wake}, db.KV{K: "account", V: accountValue}, db.KV{K: "account_source", V: sourceValue})
	return err
}

// ResumeHandoff finishes a handoff from the step it reached, so a restart picks up where it landed instead of leaving the agent in
// HANDOFF. Steps run requested -> recorded -> extracted -> released, each committed. Nothing is ended here: a daemon that was restarted
// owns no session process, and the sweep records the agent closed.
func (v *Mover) ResumeHandoff(row sessionstate.End) (err error) {
	defer catch(&err)
	m := v.M
	var release func()
	if row.Step == "ending" {
		var mine bool
		release, mine = m.Typing.TakeTerminal(row.Agent)
		if !mine {
			return nil
		}
		defer release()
	}
	end, err := sessionstate.ClaimEnd(m.Q, row)
	if err != nil || end == nil {
		return err
	}
	if end.Step == "saving_note" {
		end, _ = v.captureEnd(*end)
		if end == nil {
			return nil
		}
	}
	if end.Step != "ending" {
		return nil
	}
	if release == nil {
		var mine bool
		release, mine = m.Typing.TakeTerminal(end.Agent)
		if !mine {
			return nil
		}
		defer release()
	}
	if !v.endStillCurrent(*end) {
		return nil
	}
	v.archiveEnd(end.Agent)
	if state := must(db.GetAgentState(m.Q, end.Agent)); state != nil && state.State == states.Stalled {
		v.finishWithoutPark(*end, "handoff stopped", retainOutcome, nil)
		return nil
	}
	v.park(end.Agent, HandoffTrigger{Kind: end.Why, Reason: "resumed handoff"}, end, handoffCleared, noRetry, fromRecovery)
	return nil
}
