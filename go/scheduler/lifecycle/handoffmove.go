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
	// ApplyEndModel writes a pending model inside the end transaction and returns its raw roster changes.
	ApplyEndModel func(q db.Q, agent, model, by string) ([]sessionstate.EndModelChange, string, error)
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
func (v *Mover) closePlan(agent, kind, dest, model string) (string, string) {
	if dest != "" {
		return v.forcedPlan(agent, dest, model)
	}
	const starting = false // a close starts nothing
	return v.plan(agent, kind, starting)
}

// forcedPlan holds a person's chosen destination to the same room test.
func (v *Mover) forcedPlan(agent, dest, model string, was ...*RunsAs) (string, string) {
	m := v.M
	var projected *RunsAs
	if len(was) != 0 {
		projected = was[0]
	}
	if can := m.Launch.CanChooseModel(agent, dest, model, projected); !can.OK {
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

func (v *Mover) closeFor(agent, kind string, mode closeMode, cutOff ...string) (ok bool, why string) {
	m := v.M
	here := m.Agents.CurrentAccount(m.Q, agent)
	st := m.Status.ReadForAgent(agent, here)
	createdID := ""
	if mode == closeInPlace && must(sessionstate.CurrentEnd(m.Q, agent)) == nil {
		requested := sessionstate.End{Agent: agent, ID: newHandoffID(), Step: "ending", StepAt: m.now(), Deadline: m.now() + states.HandoffDeadlineS, Why: kind, AskedBy: "daemon", Next: "wait", SessionID: st.SessionID, Terminal: must(db.Terminal(m.Q, agent))}
		end, outcome, err := sessionstate.AskEnd(m.Q, requested, sessionstate.EndNow)
		check(err)
		if end == nil || outcome != sessionstate.EndBegan {
			return false, "the session end changed before the close"
		}
		createdID = end.ID
	}
	defer func() {
		if createdID == "" || ok {
			return
		}
		if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil && end.ID == createdID && end.Rev == 1 && end.PID == 0 && !end.RecordGap.Valid {
			_, err := sessionstate.DeleteEnd(m.Q, *end)
			check(err)
		}
	}()
	if mode == closeToMove || !keepsConversation(kind) || st.SessionID == "" || m.carried(agent, st.SessionID) == "" {
		return m.endSession(agent, "", st, nil, cutOff...)
	}
	ok, why = m.endSession(agent, st.SessionID, st, nil, cutOff...)
	if !ok { // one that outlives its terminal starts fresh from its record once it ends: that is what its wake is owed for
		if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil && end.PID != 0 {
			_, err := sessionstate.ForgetEndResume(m.Q, *end)
			check(err)
		}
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
func (v *Mover) moveToRoom(agent string, t HandoffTrigger, dest string, terminalHeld bool, held *sessionstate.End) (moved, retrySoon bool) {
	m := v.M
	if !MovableTrigger(t.Kind) {
		return false, false
	}
	here := m.Agents.CurrentAccount(m.Q, agent)
	model := ""
	if held != nil {
		model = held.NextModel
	}
	there, why := v.closePlan(agent, t.Kind, dest, model)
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
		if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
			check(err)
			return false, true
		}
	}
	planned := v.prepareMoveEnd(agent, t.Kind, t.By, there, sessionOpen, held)
	if planned == nil {
		return false, true
	}
	if held != nil {
		*held = *planned
	} else {
		held = planned
	}
	waited := must(db.GetSwitch(m.Q, agent))
	m.noteSwitch(agent, t.Kind, here, there, db.SwitchSwitching)
	running := v.E.BackgroundWork(m.Q, agent).Lines
	cutOff := ""
	if running != "" {
		cutOff = fmt.Sprintf("\n\n## Cut off by the move\nThe move stopped the background work your last session still ran (%s). Start again what you still need.", running)
	}
	if ok, why := v.closeFor(agent, t.Kind, closeToMove, cutOff); !ok {
		if current := must(sessionstate.CurrentEnd(m.Q, agent)); current != nil && current.ID == held.ID && current.PID == 0 && (current.Rev == held.Rev || current.Rev == held.Rev+2) {
			*held = *current
		}
		v.log("  %s: staying on %s - %s", agent, here, why)
		if waited != nil && waited.Phase == db.SwitchWaiting { // the tick's try off a parked account: the wait goes on
			check(db.SetSwitch(m.Q, *waited))
			m.refreshView(agent)
		}
		return false, true
	}
	current := must(sessionstate.CurrentEnd(m.Q, agent))
	if current == nil || current.ID != held.ID || current.Step != "starting" || current.Rev != held.Rev+3 {
		return false, true
	}
	*held = *current
	return v.landOnRoom(agent, t, dest, here, there, why, held)
}

// landOnRoom starts the closed agent on there, and on the next account with room when that one refuses the launch.
func (v *Mover) landOnRoom(agent string, t HandoffTrigger, dest, here, there, why string, held *sessionstate.End) (moved, retrySoon bool) {
	m := v.M
	failed := map[string]string{}
	for {
		refusedBefore, _ := must2(db.LastEventID(m.Q, agent, LaunchRefusedKind))
		ok, wakeWhy := v.land(agent, t, here, there, why, withinFit, held)
		if ok {
			return true, false
		}
		v.log("  %s: closed on %s but could not start on %s: %s", agent, here, there, textsafe.Cut(wakeWhy, 120))
		refused, _ := must2(db.LastEventID(m.Q, agent, LaunchRefusedKind))
		if dest != "" || refused <= refusedBefore || must(db.GetAgentState(m.Q, agent)).State == states.Stalled {
			if state := must(db.GetAgentState(m.Q, agent)); state != nil && state.State == states.Stalled {
				if held.Step == "starting" {
					_, err := sessionstate.DeleteEnd(m.Q, *held)
					check(err)
				}
			}
			return false, true
		}
		failed[there] = wakeWhy
		exclude := v.moveExclude(agent, here)
		maps.Copy(exclude, failed)
		if there, _ = v.place(agent, t.Kind, exclude); there == "" || there == here {
			if held.Step == "starting" && held.AskedBy == "daemon" {
				v.park(agent, t, held, handoffCleared, retriesSoon, fromLiveHandoff)
			}
			return false, true
		}
		end := must(sessionstate.PlanEndMove(m.Q, *held, there, held.NextModel))
		if end == nil {
			return false, true
		}
		*held = *end
	}
}

// land starts the next session of an agent whose last one has closed on there, and records the move. False when nothing started: the row
// still says closed, and parking it with a deadline is what brings a closed agent back. pastFit is a person's choice past the room test.
func (v *Mover) land(agent string, t HandoffTrigger, here, there, why string, pastFit bool, held *sessionstate.End) (bool, string) {
	m := v.M
	end := must(sessionstate.CurrentEnd(m.Q, agent))
	if end == nil || end.Step != "starting" || end.Next != "fresh" || end.NextAccount != there || held != nil && (end.ID != held.ID || end.Rev != held.Rev) {
		return false, "the session end changed before the move"
	}
	m.noteSwitch(agent, t.Kind, here, there, db.SwitchStarting)
	m.Agents.MeasureBegin(m.Q, agent, there)
	lastWake, _ := must2(db.LastEventID(m.Q, agent, "wake"))
	woke, wakeWhy := m.wakeAgent(agent, WakeOpts{MovedTo: there, Person: pastFit})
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
	moved, _ = v.moveToRoom(agent, t, "", terminalFree, nil)
	return moved, nil
}

// PerformHandoff runs the pipeline, committing each step. True when the agent ended parked cleanly or the handoff was deferred (a defer
// counts nothing against it: the trigger is a condition and fires again), false when it degraded.
func (v *Mover) PerformHandoff(agent string, t HandoffTrigger, dest string) (ok bool, err error) {
	defer catch(&err)
	defer v.M.lockAgent(agent)()
	return v.performHandoff(agent, t, dest, "")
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
func (v *Mover) performHandoff(agent string, t HandoffTrigger, dest, model string) (bool, error) {
	m := v.M
	if existing := must(sessionstate.CurrentEnd(m.Q, agent)); existing != nil {
		requested := v.handoffRequest(agent, t, "", "")
		if dest != "" {
			requested.Next, requested.NextAccount, requested.NextModel = "fresh", dest, model
		}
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
	if !settled {
		if deferred, err := v.deferForBusyTurn(agent, t, dest, now); deferred || err != nil {
			return deferred, err
		}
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
		ok, stale := v.perform(agent, t, dest, model, observed, mark)
		return ok || stale, nil
	}
	// A kept move carries its model into the end before the close is asked of it.
	model, _ = must2(db.Meta(m.Q, db.MoveModelMeta(agent)))
	by, _ := must2(db.Meta(m.Q, moveByKey(agent)))
	if by != "" {
		t.By = by
	}
	ok, stale := v.perform(agent, t, kept.To, model, observed, mark)
	if stale {
		return true, nil
	}
	if landed := must(db.GetAgentState(m.Q, agent)); landed == nil || landed.Account.String != kept.To { // as moveIdle reads it
		m.moveFailed(agent, kept.To, fmt.Sprintf("a %s handoff came first and could not take it there", t.Kind))
	}
	return ok, nil
}

// deferForBusyTurn puts a handoff off while the agent's turn or background work runs; a forced move cannot be, and says so.
func (v *Mover) deferForBusyTurn(agent string, t HandoffTrigger, dest string, now int64) (bool, error) {
	m := v.M
	busy := m.sessionBusy
	if wallTrigger(t.Kind) {
		busy = m.wallBusy // the move stops background work nothing waits on
	}
	if !busy(agent) {
		return false, nil
	}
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

func (v *Mover) perform(agent string, t HandoffTrigger, dest, model string, observed *db.AgentState, mark int64) (ok, stale bool) {
	m := v.M
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return false, true
	}
	defer func() { release() }()
	if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
		check(err)
		return false, true
	}
	acct := m.Agents.CurrentAccount(m.Q, agent)
	st := m.Status.ReadForAgent(agent, acct)
	terminal := ""
	if observed != nil {
		terminal = observed.Terminal.String
	}
	requested := v.handoffRequest(agent, t, st.SessionID, terminal)
	if dest != "" {
		requested.Next, requested.NextAccount, requested.NextModel = "fresh", dest, model
	}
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
	release() // the note's capture is slow, and a stop meanwhile needs the terminal
	release = func() {}
	end, ok = v.captureEnd(*end)
	if end == nil {
		return false, true
	}
	again, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return false, true
	}
	release = again
	if !v.endStillCurrent(*end) {
		return false, true
	}
	v.archiveEnd(agent)

	moved, retrySoon := v.moveToRoom(agent, t, dest, terminalHeld, end)
	if moved {
		v.finishWithoutPark(*end, "", retainOutcome, nil)
		return ok, false
	}
	if landed := must(db.GetAgentState(m.Q, agent)); landed != nil && landed.State == states.Stalled {
		v.finishWithoutPark(*end, "stalled on the move", retainOutcome, nil)
		return false, false
	}
	if landed := must(db.GetAgentState(m.Q, agent)); t.Kind == "forced" && landed != nil && !landed.Closed() {
		v.undoForcedMove(*end, prior)
		return false, false
	}
	if !v.endStillCurrent(*end) {
		return false, true
	}
	cleared, why := v.reclaim(agent, t.Kind)
	if cleared {
		// The close transaction already wrote its park and history.
		return ok, false
	}
	current := must(sessionstate.CurrentEnd(m.Q, agent))
	if current == nil || current.ID != end.ID || current.PID != 0 {
		return ok, false
	}
	if current.Rev != end.Rev && current.Rev != end.Rev+2 {
		return false, true
	}
	end = current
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
	cutOff := fmt.Sprintf("\n\n## Cut off by the clear\nThis session was cleared with background work still running (%s); it was told %s earlier and asked to stop it. That work is gone - rerun it if it still matters.\n", running, timefmt.Ago(now-since))
	return v.closeNow(agent, kind, cutOff)
}

func must2opt(v int64, ok bool, err error) int64 {
	if err != nil || !ok {
		return 0
	}
	return v
}

func (v *Mover) closeNow(agent, kind string, cutOff ...string) (bool, string) {
	return v.closeFor(agent, kind, closeInPlace, cutOff...)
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

type parkPlan struct {
	wake                 int64
	reason               verdict.ParkReason
	detail, account      string
	accountValue, source any
	failed               bool
}

// BindClose supplies the readings and transactional park work used when a close finishes.
func (v *Mover) BindClose() {
	v.M.applyEndModel = func(q db.Q, agent, model, by string) ([]sessionstate.EndModelChange, string, error) {
		if v.E.ApplyEndModel == nil {
			return nil, "the chosen model cannot be applied here", nil
		}
		return v.E.ApplyEndModel(q, agent, model, by)
	}
	v.M.closePark = func(end sessionstate.End) parkPlan {
		return v.planPark(end.Agent, end.Why, handoffCleared, noRetry)
	}
	v.M.closeParkIn = func(q db.Q, end sessionstate.End, plan parkPlan) error {
		return v.parkHandoffIn(q, end.Agent, end.Why, plan.account, plan.reason, plan.wake, plan.accountValue, plan.source, fromRecovery)
	}
}

// planPark reads usage outside the close transaction; a changed end must be planned again.
func (v *Mover) planPark(agent, kind string, cleared, retrySoon bool) parkPlan {
	m := v.M
	now := m.now()
	acct, source, have := v.E.Reading(m.Q, agent)
	shortRetry := !have || source == "assumed" || kind == "forced" || retrySoon
	var wake int64
	var failed bool // a handoff that did not clear counts as a try of the stop, written once the park is
	switch {
	case shortRetry:
		wake = now + states.AssumedAccountRecheckS
	case usageTrigger(kind) || kind == states.ByHandMark:
		w := v.E.Windows(acct, agent)
		wake = v.E.WakeAfter(kind, w.ShortReset, w.LongReset, now)
	default:
		// Not a wall: the context is handled by the close, but the wake is still what hands the agent its record back.
		wake = now
		failed = !cleared
	}
	label, reason := kind, parkReason(kind, shortRetry)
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
	return parkPlan{wake: wake, reason: reason, detail: detail, account: acct, accountValue: acctV, source: srcV, failed: failed}
}

// park is where a handoff that reached its close ends: parked until it may be woken.
func (v *Mover) park(agent string, t HandoffTrigger, end *sessionstate.End, cleared, retrySoon, recovery bool) {
	m := v.M
	mark := must(db.EventMark(m.Q))
	observed := must(db.GetAgentState(m.Q, agent))
	plan := v.planPark(agent, t.Kind, cleared, retrySoon)
	wake, reason, detail, acct, acctV, srcV, failed := plan.wake, plan.reason, plan.detail, plan.account, plan.accountValue, plan.source, plan.failed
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

// undoForcedMove puts back what a forced move wrote before it failed to close the session.
func (v *Mover) undoForcedMove(end sessionstate.End, prior string) {
	agent := end.Agent
	v.finishWithoutPark(end, "forced move did not happen", forceDegraded, func(q db.Q) error {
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
}

// ResumeHandoff finishes a handoff from the step it reached, so a restart picks up where it landed instead of leaving the agent in
// HANDOFF. Steps run requested -> recorded -> extracted -> released, each committed. Nothing is ended here: a daemon that was restarted
// owns no session process, and the sweep records the agent closed.
func (v *Mover) ResumeHandoff(row sessionstate.End) (err error) {
	defer catch(&err)
	if row.PID != 0 {
		return v.SettleEnding(row.Agent)
	}
	m := v.M
	if row.Step == "starting" {
		return v.recoverEndStart(row)
	}
	release, mine := m.Typing.TakeTerminal(row.Agent)
	if !mine {
		return nil
	}
	defer release()
	if why, err := m.settleBeforeAction(row.Agent); err != nil || why != "" {
		return err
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
	if !v.endStillCurrent(*end) {
		return nil
	}
	if end.RecordGap.Valid {
		v.archiveEnd(end.Agent)
	}
	if m.agentState(end.Agent).Engaged() {
		return nil
	}
	if _, status := m.termSession(end.Agent); status != "" {
		v.endRecoveredSession(*end)
		return nil
	}
	v.closeGoneSession(*end)
	return nil
}

// endRecoveredSession ends the session an interrupted end found still up.
func (v *Mover) endRecoveredSession(observed sessionstate.End) {
	m := v.M
	end := &observed
	if end.ResumeSession != "" || end.CutOff != "" {
		end = must(sessionstate.ReleaseEndProcess(m.Q, *end))
		if end == nil {
			return
		}
	}
	if end.Next == "wait" {
		v.reclaim(end.Agent, end.Why)
		return
	}
	st := m.Status.ReadForAgent(end.Agent, m.Agents.CurrentAccount(m.Q, end.Agent))
	if end.Next == "nothing" {
		st.SessionID = end.SessionID
		m.endStoppedStart(end.Agent, st)
		return
	}
	resume := ""
	if end.Next == "resume" {
		resume = end.SessionID
	}
	m.endSession(end.Agent, resume, st, nil)
}

// closeGoneSession closes the terminal left by a session already gone, and finishes its end once the terminal is.
func (v *Mover) closeGoneSession(observed sessionstate.End) {
	m := v.M
	state := must(db.GetAgentState(m.Q, observed.Agent))
	resume := observed.ResumeSession
	if resume == "" && (observed.Next == "resume" || observed.Next == "nothing") {
		resume = observed.SessionID
	}
	end := must(sessionstate.KeepEndProcess(m.Q, observed, 0, 0, m.now()+OrphanGiveUpS, observed.SessionID, observed.Terminal, resume, observed.CutOff))
	if end == nil {
		return
	}
	if state != nil && state.Terminal.String != "" {
		if !m.closeLeftTerminal(*end, state.Terminal.String) {
			return
		}
		check(sessionstate.Terminal(m.Q, end.Agent, "", state.Worktree.String))
	}
	st := m.Status.ReadForAgent(end.Agent, m.Agents.CurrentAccount(m.Q, end.Agent))
	m.finishClosedEnd(*end, st)
}

// closeLeftTerminal is whether the terminal is gone, closing it if it is still there.
func (m *Manager) closeLeftTerminal(end sessionstate.End, handle string) bool {
	if !m.Term.Available() {
		return false
	}
	if present, known := m.terminalPresence(handle); known && !present {
		return true
	}
	if closed, _ := m.Term.CloseTerminal(handle); closed {
		return true
	}
	if stillPresent, known := m.terminalPresence(handle); known && stillPresent {
		m.releaseClosingEnd(end)
	}
	return false
}

func (v *Mover) recoverEndStart(observed sessionstate.End) error {
	m := v.M
	release, mine := m.Typing.TakeTerminal(observed.Agent)
	if !mine {
		return nil
	}
	defer release()
	pending, stop, err := m.settleWakeLaunch(observed.Agent)
	if err != nil || pending {
		return err
	}
	if stop {
		st := m.Status.ReadForAgent(observed.Agent, m.Agents.CurrentAccount(m.Q, observed.Agent))
		m.endStoppedStart(observed.Agent, st)
		return nil
	}
	end := must(sessionstate.CurrentEnd(m.Q, observed.Agent))
	if end == nil || end.ID != observed.ID || end.Step != "starting" {
		return nil
	}
	if end.Next == "nothing" {
		m.stopStartingEnd(end.Agent, *end)
		return nil
	}
	row := must(db.GetAgentState(m.Q, end.Agent))
	if row == nil || !m.sessionAlive(end.Agent) && (row.Terminal.String == "" || !m.Delivery.SessionStillDrawn(row.Terminal.String)) {
		return nil
	}
	if row.Closed() {
		check(sessionstate.Up(m.Q, end.Agent))
	}
	var launched *sessionstate.End
	if end.LaunchRev == end.Rev || end.LaunchRev == 0 && (end.NextAccount == "" || end.NextAccount == row.Account.String) && (end.NextModel == "" || end.Applied != "") {
		launched = end
	}
	st := m.Status.ReadForAgent(end.Agent, m.Agents.CurrentAccount(m.Q, end.Agent))
	stop, err = sessionstate.CompleteEndStart(m.Q, end.Agent, launched, m.now(), func(q db.Q, current sessionstate.End) error {
		return m.keepMoveAfterStart(q, current, row.Account.String)
	}, st.SessionID)
	if err != nil || !stop {
		return err
	}
	m.endStoppedStart(end.Agent, st)
	return nil
}
