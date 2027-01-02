package lifecycle

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrank"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// A failed statement inside the manager unwinds to the exported method that was called, which returns it as the error.
type failure struct{ err error }

func check(err error) {
	if err != nil {
		panic(failure{fmt.Errorf("database: %w", err)})
	}
}

func must[T any](v T, err error) T {
	check(err)
	return v
}

// ConfigError is an agent's own unreadable configuration, which the callers stall by name rather than treat as the daemon's fault.
type ConfigError struct{ Err error }

func (c *ConfigError) Error() string { return c.Err.Error() }
func (c *ConfigError) Unwrap() error { return c.Err }

func catch(err *error) {
	switch r := recover().(type) {
	case nil:
	case failure:
		*err = r.err
	case *ConfigError:
		*err = r
	default:
		panic(r)
	}
}

// Words other code matches on.
const (
	// TypingElsewhere is what a refusal says when the terminal lock is held by whoever is typing.
	TypingElsewhere = "someone else is typing at this agent"
	RestartOwedKind = "restart_owed"
	MoveOwedKind    = states.MoveOwedKind
	// CacheExpiredCause is the cause of a start that began a new conversation because the prompt cache had lapsed (CacheExpired).
	CacheExpiredCause = "cache_expired" // the one word db.NoteSessionStart dates by
	Unconfirmed       = "the process table could not be confirmed just now"
	StillEndingWhy    = "not started - its last session is still running past its closed terminal"
	NothingWaiting    = "nothing is waiting for it; it is woken when something is sent to it"
)

// CloseOpts are the ways a close can differ: Force waits for a working agent's turn to end; Discard is a fresh start, which gives up the
// conversation on purpose.
type CloseOpts struct {
	Force, Discard bool
	By             string
	// StopSubagents ends a session whose own subagents run past its turn, and them with it: a person's restart.
	StopSubagents bool
	// Person is a close a person asked for: a screen that shows neither a turn nor a dialog (it cannot be read) does not hold it.
	Person       bool
	restart      *owedRestart // the restart this close is for, nil for none
	expectedStop *db.AgentState
}

func sameStoppedSession(row, expected *db.AgentState) bool {
	return row != nil && expected != nil && row.State == states.Stalled && row.StopKind == expected.StopKind &&
		row.StopSince == expected.StopSince && row.Terminal == expected.Terminal && row.ClosedAt == expected.ClosedAt &&
		row.Worktree == expected.Worktree && row.Account == expected.Account
}

func (m *Manager) cacheExpiredAt(agent, session string, now int64) bool {
	if session == "" {
		return false
	}
	return m.cachePast(agent, session, now)
}

// cachePast is whether the session's prompt cache has lapsed by its clock.
func (m *Manager) cachePast(agent, session string, now int64) bool {
	until, ok := m.cacheUntil(agent, session)
	return !ok || now >= until
}

// cacheUntil is when the session's prompt cache stops serving a resume: its last response, plus its TTL, less the margin a resume needs;
// with no TTL in the transcript, ResumeWarmS after the agent last did anything. ok is false with neither.
func (m *Manager) cacheUntil(agent, session string) (until int64, ok bool) {
	if at, ttl, ttlKnown, ok := m.Handoff.CacheClock(m.Q, agent, session); ok && ttlKnown {
		return at + ttl - m.Handoff.CacheMargin(ttl), true
	}
	last, ok := must2(db.LastActivity(m.Q, agent))
	return last + states.ResumeWarmS, ok
}

// CacheUntil is when this agent's prompt cache stops serving a resume, by the clock a wake reads (cachePast): of the session a wake
// would resume, the closed one's when closed, else the live one's. ok is false when there is nothing to resume or nothing to go by. The
// wake's other reasons for a fresh start are not in it.
func (m *Manager) CacheUntil(agent string) (until int64, ok bool, err error) {
	defer catch(&err)
	row := must(db.GetAgentState(m.Q, agent))
	session := ""
	if row != nil {
		session = row.ResumeSession.String
		if row.Closed() && session == "" {
			return 0, false, nil
		}
	}
	until, ok = m.cacheUntil(agent, session)
	return until, ok, nil
}

func must2[A, B any](a A, b B, err error) (A, B) {
	check(err)
	return a, b
}

// ShouldClose: is this agent holding memory for nothing? Closing is about the machine, not the account, so the question is whether
// anyone is using this session and whether we can bring it back. It is not when the agent is working or being handed off, a human has
// to look at it, someone is waiting on it (unless it is PARKED, or the cache is already gone), we cannot name the session we would
// resume, or a close of it failed within the last idle window. The session id is the asymmetric trade:
// memory is recoverable the moment anything wants it, and a working context is not.
func (m *Manager) ShouldClose(agent, state string, row *db.AgentState, now int64, sessionID string) (yes bool, err error) {
	defer catch(&err)
	in, read := m.closeInputs(agent, state, row, now, sessionID)
	return read && closeVerdict(in), nil
}

// closeInputs is what closeVerdict weighs; read is false when the first reasons already keep the session, and the rest was not read.
func (m *Manager) closeInputs(agent, state string, row *db.AgentState, now int64, sessionID string) (in closeInput, read bool) {
	_, open := row.Session()
	in = closeInput{
		Busy:      m.agentState(agent).Busy() || state == states.Handoff || state == states.Stalled,
		NoSession: !open,
		Parked:    state == states.Parked, SessionID: sessionID, Now: now, IdleCloseS: states.IdleCloseS,
	}
	if in.Busy || in.NoSession { // closeVerdict says no whatever else is read
		return in, false
	}
	in.BgHolds = must(m.Delivery.BgHolds(m.Q, agent, now))
	in.Queued = len(must(db.QueuedFor(m.Q, agent))) > 0
	in.CacheExpired = m.cacheExpiredAt(agent, sessionID, now)
	in.CloseFailedAt, in.CloseFailed = must2(db.LastEventTS(m.Q, agent, "close_failed"))
	in.IdleSince, in.IdleKnown = must2(m.Delivery.IdleSince(m.Q, agent))
	in.AnsweredTurn = m.Handoff.AnsweredTurn(m.Q, agent)
	in.BgOwesNothing = must(m.Delivery.BgOwesNothing(m.Q, agent))
	in.BgMayStop = must(m.Delivery.BgMayStop(m.Q, agent, now))
	return in, true
}

// closeInput is what the close decision reads. The fields after SessionID are only read once the first ones leave it open.
type closeInput struct {
	Busy, NoSession, Parked bool
	SessionID               string
	Now, IdleCloseS         int64

	BgHolds, Queued, CacheExpired bool
	CloseFailedAt                 int64
	CloseFailed                   bool
	IdleSince                     int64
	IdleKnown                     bool
	AnsweredTurn                  bool
	BgOwesNothing, BgMayStop      bool
}

// closeVerdict is ShouldClose over its inputs, in the order the reasons are weighed.
func closeVerdict(in closeInput) bool {
	switch {
	case in.Busy || in.NoSession:
		return false
	case in.BgHolds:
		return false // work is still running behind the prompt
	case in.SessionID == "":
		return false // nothing to resume; losing the context costs more
	case in.Queued && !in.Parked && !in.CacheExpired:
		return false // work is waiting and the cache is warm; closing would only delay it
	case in.CloseFailed && in.Now-in.CloseFailedAt < in.IdleCloseS:
		return false // the close did not end it; it is not tried again every tick
	case !in.IdleKnown:
		return false // nothing has ever been seen from it
	}
	// An agent told to finish its background work and shown nothing since is closed now, whatever its idle time: the time it was given
	// is its grace. So is one that has answered the ask for its handoff note: that turn restarted its idle clock.
	if in.Now-in.IdleSince >= in.IdleCloseS || in.AnsweredTurn || (in.BgOwesNothing && in.BgMayStop) {
		return true
	}
	return false
}

// TriggersApply: would the daemon act on this agent's triggers at all? A closed agent has no session to hand off, and an agent with no
// terminal has nowhere to run. A parked or degraded row is already past its wall: the tick waits on its wake_at.
func TriggersApply(row *db.AgentState) bool {
	_, open := row.Session()
	return open && row.State != states.Parked && row.State != states.Degraded
}

// WakeCause is what the tick wakes a closed agent for.
type WakeCause struct {
	Kind, What string
	Requests   []*db.Request
	Task       int64
}

// ClosedWakeCause is the one list the tick wakes by and the screens read "the next tick wakes it" from. An undelivered request whose
// task is blocked on record is no cause: the wake is refused for it every tick. Nor is one the holder rule keeps back (a task of the agent's
// behind the one it holds), nor a request told before the close.
// An exception: a holder with its task in hand (begun or sent) is woken for what waits behind it.
func (m *Manager) ClosedWakeCause(agent string, row *db.AgentState) (c *WakeCause, err error) {
	defer catch(&err)
	if row == nil || !row.Closed() {
		return nil, nil
	}
	if owed := m.restartOwed(agent, row); owed != nil {
		return &WakeCause{Kind: "restart", What: "a restart that has not started it again", Task: must(db.DoingTask(m.Q, agent))}, nil
	}
	if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil && end.Step == "starting" && (end.Next == "fresh" || end.Next == "resume") {
		return &WakeCause{Kind: "restart", What: "a session end that has not started it again", Task: must(db.DoingTask(m.Q, agent))}, nil
	}
	var waiting []*db.Request
	inHand := must(db.CurrentTaskStillAsking(m.Q, agent))
	if inHand && retryingLogin(row) {
		return &WakeCause{Kind: "work", What: "a task interrupted by a refused login", Task: must(db.DoingTask(m.Q, agent))}, nil
	}
	for _, r := range must(db.UndeliveredFor(m.Q, agent)) {
		if must(m.Delivery.HeadTaskBlocked(m.Q, agent, r)) {
			continue
		}
		if !must(db.HeldByHolder(m.Q, agent, r)) || inHand {
			waiting = append(waiting, r)
		}
	}
	if len(waiting) > 0 {
		return &WakeCause{Kind: "work", What: fmt.Sprintf("%d waiting request(s)", len(waiting)), Requests: waiting}, nil
	}
	return nil, nil
}

// ResumableWithoutTerminal: a closed agent whose pane closed with its session and whose worktree is still there is woken (resuming),
// not started fresh.
func (m *Manager) ResumableWithoutTerminal(row *db.AgentState) bool {
	return row.Closed() && row.Terminal.String == "" && m.keptWorktree(row) != ""
}

// keptWorktree is the worktree a closed agent's wake starts in: the one its row records while it is there, or its own from the pool
// even when the folder is gone, which the wake makes again at the same path; "" for none.
func (m *Manager) keptWorktree(row *db.AgentState) string {
	if wt := m.Spawn.WorktreePath(row.Worktree.String); wt != "" || m.Desks == nil {
		return wt
	}
	path := worktreepaths.RecordedPath(row.Worktree.String)
	if path == "" {
		return ""
	}
	var held int
	check(m.Q.QueryRow("SELECT COUNT(*) FROM worktree_folders WHERE path = ? AND holder = ?", path, row.Agent).Scan(&held))
	if held == 0 {
		return ""
	}
	return path
}

// retryingLogin is an interrupted session released for another try. Its task may already have been delivered.
func retryingLogin(row *db.AgentState) bool {
	return row != nil && row.State == states.Queued && row.StopRetryAt.Valid && stoppedAs(row, verdict.StuckLogin)
}

// StartOrWakeNeeded is ("start" | "wake", what) when the daemon owes this agent a session; kind "" otherwise. The one decision the tick
// and the daemon's start both act on: an agent with work waiting and no terminal is started, a closed one with a cause is woken.
func (m *Manager) StartOrWakeNeeded(agent string, row *db.AgentState) (kind, what string, err error) {
	defer catch(&err)
	owes := m.workOwed(agent, row)
	return owes.Kind, owes.What, nil
}

type owedWork struct {
	Kind, What string
	Requests   []*db.Request
	Task       int64
}

func (m *Manager) workOwed(agent string, row *db.AgentState) owedWork {
	if row != nil && (row.State == states.Stalled || !states.Evaluated[row.State]) {
		return owedWork{}
	}
	if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil && end.Step != "starting" {
		return owedWork{}
	}
	if pane, _ := row.Session(); pane == "" && !m.ResumableWithoutTerminal(row) {
		requests := must(db.QueuedFor(m.Q, agent))
		if retryingLogin(row) && must(db.CurrentTaskStillAsking(m.Q, agent)) {
			return owedWork{Kind: "start", What: "work waiting", Task: must(db.DoingTask(m.Q, agent))}
		}
		if len(requests) > 0 {
			return owedWork{Kind: "start", What: "work waiting", Requests: requests}
		}
		return owedWork{}
	}
	cause, err := m.ClosedWakeCause(agent, row)
	check(err)
	if cause == nil {
		return owedWork{}
	}
	return owedWork{Kind: "wake", What: cause.What, Requests: cause.Requests, Task: cause.Task}
}

// WorkRank ranks the work selected by the lifecycle, including a due wake.
func (m *Manager) WorkRank(agent string, row *db.AgentState) (rank workrank.WorkRank, err error) {
	defer catch(&err)
	owes := m.workOwed(agent, row)
	if owes.Kind == "" && row != nil && row.WakeAt.Valid && row.WakeAt.Int64 != 0 && row.WakeAt.Int64 <= m.now() && (row.State == states.Parked || row.State == states.Degraded) {
		owes = owedWork{Kind: "due", Requests: must(db.QueuedFor(m.Q, agent))}
	}
	if owes.Kind == "" {
		return workrank.WorkRank{Tier: 5}, nil
	}
	if len(owes.Requests) > 0 {
		inHand := must(db.CurrentTaskStillAsking(m.Q, agent))
		var eligible []*db.Request
		for _, request := range owes.Requests {
			if must(m.Delivery.HeadTaskBlocked(m.Q, agent, request)) {
				continue
			}
			if !must(db.HeldByHolder(m.Q, agent, request)) || inHand {
				eligible = append(eligible, request)
			}
		}
		return workrank.RequestRanks(m.Q, eligible)
	}
	return workrank.TaskWorkRank(m.Q, owes.Task)
}

// WouldWake: is anything actually trying to wake this closed agent? A deadline already due while parked or degraded, or a
// cause the main pass wakes a closed row for. A screen gates on this first, so "waiting" only shows next to a wait that is happening.
func (m *Manager) WouldWake(row *db.AgentState) (yes bool, err error) {
	if row == nil || !row.Closed() {
		return false, nil
	}
	if m.wakeDue(row) {
		return true, nil
	}
	c, err := m.ClosedWakeCause(row.Agent, row)
	return c != nil, err
}

// wakeDue is whether the deadline of a parked or degraded row has come.
func (m *Manager) wakeDue(row *db.AgentState) bool {
	return row.WakeAt.Valid && row.WakeAt.Int64 != 0 && row.WakeAt.Int64 <= m.now() && (row.State == states.Parked || row.State == states.Degraded)
}

// WaitingFor: is anything waiting to be told to agent - its effective head, an answer to something it asked, or a say (never a head, but
// still owed a delivery with nothing else queued). A closed agent is woken for that and nothing else.
func (m *Manager) WaitingFor(agent string) (yes bool, err error) {
	defer catch(&err)
	return m.waitingFor(agent), nil
}

// RecordOwedKey is the cursor a handoff's close sets: the agent's work went into the record, and the session that carried it is gone.
func RecordOwedKey(agent string) string { return "record_owed:" + agent }

// recordDue: a handoff closed this agent's session and its park has run out, so the wake is owed whatever else waits - the fresh session
// is handed the record, as the in-place wake of a cleared terminal session was.
func (m *Manager) recordDue(agent string) bool {
	if must(db.Cursor(m.Q, RecordOwedKey(agent))) == 0 {
		return false
	}
	row := must(db.GetAgentState(m.Q, agent))
	return row != nil && row.WakeAt.Valid && row.WakeAt.Int64 != 0 && row.WakeAt.Int64 <= m.now()
}

// wallCutDue: a wall closed this agent mid-work with its conversation kept, and it is to start now: its park has run out, or it has none
// (a move's start).
func (m *Manager) wallCutDue(agent string) bool {
	row := must(db.GetAgentState(m.Q, agent))
	return m.wallCut(agent, row) && (row.WakeAt.Int64 == 0 || row.WakeAt.Int64 <= m.now())
}

func (m *Manager) waitingFor(agent string) bool {
	if retryingLogin(must(db.GetAgentState(m.Q, agent))) && must(db.CurrentTaskStillAsking(m.Q, agent)) {
		return true
	}
	return m.recordDue(agent) || m.wallCutDue(agent) ||
		must(m.Delivery.EffectiveHead(m.Q, agent)) != nil ||
		len(must(db.SendNowPending(m.Q, agent))) > 0
}

// ColdBeforeTyping closes an open session whose cache has expired instead of telling it what waits, when the wake that follows would start
// a fresh one (freshOrResume) and deliver the same line there. A session the wake would only resume stays open and is told: the resume
// reads the whole transcript again just as the line does. closed is false with tried false when none of this applies.
func (m *Manager) ColdBeforeTyping(agent string, row *db.AgentState, now int64, st SessionStatus) (tried, closed bool, err error) {
	defer catch(&err)
	if must(db.DoingTask(m.Q, agent)) == 0 && m.waitingFor(agent) && m.leaveGoneSession(agent, st, goneOpts{}) {
		return true, true, nil // a session on a machine that is away is not typed into: the wake starts a new one where placement says
	}
	if must(m.Delivery.BgHolds(m.Q, agent, now)) || !m.cacheExpiredAt(agent, st.SessionID, now) {
		return false, false, nil
	}
	if now-must(db.Cursor(m.Q, "cold_close_try:"+agent)) < states.IdleCloseS {
		return false, false, nil // a close just failed: type as usual, not held forever
	}
	head := must(m.Delivery.EffectiveHead(m.Q, agent))
	found := must(m.Delivery.ForgottenResolve(m.Q, agent, row, now))
	if found != nil {
		head = found.Head
	}
	told := head != nil && (found != nil || must(db.Cursor(m.Q, "notify:"+agent)) == head.ID) && !must(m.Delivery.SessionChanged(m.Q, agent))
	if head == nil || told || !m.wakesFresh(agent, row, st.SessionID, now) {
		return false, false, nil
	}
	ok, _, err := m.CloseAgent(agent, st, CloseOpts{})
	if err != nil {
		return true, false, err
	}
	if !ok {
		check(db.SetCursor(m.Q, "cold_close_try:"+agent, now))
	}
	return true, ok, nil
}

// wakesFresh is whether the wake of this open agent, were its session closed now, would start a new one (freshOrResume).
func (m *Manager) wakesFresh(agent string, row *db.AgentState, session string, now int64) bool {
	return m.nextStart(agent, row, session, now).Why != ""
}

// nextStart is how the wake of this agent, were its session closed now, would start (freshOrResume).
func (m *Manager) nextStart(agent string, row *db.AgentState, session string, now int64) start {
	const restartFresh, warm = false, false
	closed := *row
	closed.ResumeSession.String, closed.ResumeSession.Valid = session, session != ""
	kind, owes := must2(db.CloseOwedHandoff(m.Q, agent, now, now))
	return m.freshOrResume(agent, &closed, WakeOpts{}, restartFresh, warm, noteOwed{owes: owes, kind: kind})
}

// CacheExpired is whether the agent's next send would start a new conversation because its prompt cache has lapsed: the start the wake
// records as CacheExpiredCause. A level from the clock, true from the moment the cache lapses, not from the send.
func (m *Manager) CacheExpired(agent string) (yes bool, err error) {
	defer catch(&err)
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return false, nil
	}
	now := m.now()
	session := row.ResumeSession.String
	if row.ClosedAt.Int64 == 0 { // open: the session a send would close is the live one (ColdBeforeTyping)
		session = m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent)).SessionID
	}
	if !m.cacheExpiredAt(agent, session, now) {
		return false, nil
	}
	return m.nextStart(agent, row, session, now).Why == freshTooBig, nil
}

// noteAbandoned says why the work behind this agent's prompt is being stopped, once a stretch: the close that stops it is the only
// place this is known, since the session is marked closed, and the work gone, before the next sweep looks.
func (m *Manager) noteAbandoned(agent string, now int64) {
	if must(db.Cursor(m.Q, "bg_stop_noted:"+agent)) != 0 {
		return
	}
	check(db.SetCursor(m.Q, "bg_stop_noted:"+agent, now))
	prompted := max(must(m.Delivery.BgToldAt(m.Q, agent)), must(db.Cursor(m.Q, "stale_bg_told:"+agent)))
	silent, _ := must2(m.Delivery.BgSilentS(m.Q, agent, now))
	must(db.AddEvent(m.Q, agent, "background_abandoned",
		db.KV{K: "prompted_s", V: now - prompted}, db.KV{K: "silent_s", V: silent},
		db.KV{K: "why", V: "background work still running " + timefmt.Ago(states.BgGraceS) + " after the agent was told to finish or stop it, with nothing shown"}))
}

// CloseAgent gives the machine back an idle agent's memory, its terminal closed with its session. This is not a handoff: no context is reclaimed,
// because nothing is wrong with this agent's context - it is simply not being used. The session id is recorded so waking can resume
// that same session, and so is a handoff record. The id is the caller's reading, the one ShouldClose approved: reading it again here
// would let the predicate check one value and the act store another, in the one place where the difference means closing with no way
// back.
func (m *Manager) CloseAgent(agent string, st SessionStatus, o CloseOpts) (ok bool, said string, err error) {
	ok, said, _, err = m.CloseAgentCause(agent, st, o)
	return ok, said, err
}

// CloseCause is which kind of reason left a session open, for a caller that words it anew.
type CloseCause int

// The causes a close is refused for.
const (
	CloseFailed      CloseCause = iota // the session or its terminal would not end, and any reason not below
	CloseNoSessionID                   // nothing to resume it by
	CloseWorking                       // mid-turn, mid-handoff, or its turn was not seen to end
	CloseDialog                        // a dialog waits on a person, or the screen cannot be read
	CloseBackground                    // background work still runs
)

// CloseAgentCause is CloseAgent with why it left the session open as a cause too.
func (m *Manager) CloseAgentCause(agent string, st SessionStatus, o CloseOpts) (ok bool, said string, cause CloseCause, err error) {
	defer catch(&err)
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		if o.Person && o.restart == nil {
			stopped, err := m.stopStartingWake(agent, o.By)
			if err != nil {
				return false, "", CloseFailed, err
			}
			if stopped {
				return true, addr.Ref(agent) + ": the start will be stopped", CloseFailed, nil
			}
		}
		return false, TypingElsewhere + "; not closing", CloseFailed, nil
	}
	defer release()
	wake := must(db.WakeLaunchOf(m.Q, agent))
	why, err := m.settleBeforeAction(agent)
	if err == nil && why != "" && o.Person && o.restart == nil && must(db.WakeLaunchOf(m.Q, agent)) != nil {
		return m.stopHeldStart(agent, o.By, why)
	}
	if err != nil || why != "" {
		return false, why, CloseFailed, err
	}
	if wake != nil {
		st = m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
	}
	if o.Person && o.restart == nil {
		if ok, why := m.stopHandoffForClose(agent, o.By); !ok {
			return false, why, CloseFailed, nil
		}
	}
	ok, said, cause = m.closeAgent(agent, st, o)
	if ok && o.Person && o.restart == nil {
		if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil && end.Why == "stop" && end.Step == "starting" && end.Next == "nothing" {
			m.stopStartingEnd(agent, *end)
		}
	}
	return ok, said, cause, nil
}

// stopHeldStart is a person's Stop of a start not yet settled: why is what kept it unsettled, answered when the Stop cannot be kept.
func (m *Manager) stopHeldStart(agent, by, why string) (ok bool, said string, cause CloseCause, err error) {
	stopped, err := m.stopStartingWake(agent, by)
	if err != nil || !stopped {
		return false, why, CloseFailed, err
	}
	_, stop, err := m.settleWakeLaunch(agent) // a start held at a screen is ended now; any other when it can be read
	if err == nil && stop {                   // its session was up after all
		m.endStoppedStart(agent, m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent)))
	}
	return err == nil, addr.Ref(agent) + ": the start will be stopped", CloseFailed, err
}

type heldAgent struct {
	row     *db.AgentState
	st      SessionStatus
	release func() // safe to call again
}

// holdClosed takes a closed agent's terminal and settles it before its conversation is dropped. why is what stands in the way; the
// terminal is then released.
func (m *Manager) holdClosed(agent string, st SessionStatus, o CloseOpts) (held heldAgent, why string, err error) {
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return held, TypingElsewhere + "; not closing", nil
	}
	held = heldAgent{st: st, release: sync.OnceFunc(release)}
	kept := false
	defer func() {
		if !kept {
			held.release()
		}
	}()
	wake := must(db.WakeLaunchOf(m.Q, agent))
	if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
		return held, why, err
	}
	if wake != nil {
		held.st = m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
	}
	held.row = must(db.GetAgentState(m.Q, agent))
	if held.row == nil {
		return held, addr.Ref(agent) + " has never been started", nil
	}
	if held.row.Closed() && o.Person && o.restart == nil && must(db.HasSessionEnd(m.Q, agent)) {
		if ok, why := m.stopHandoffForClose(agent, o.By); !ok {
			return held, why, nil
		}
	}
	kept = true
	return held, "", nil
}

// CloseFresh ends this agent's session, if one runs, and forgets the one it would resume: its next wake is a new conversation that
// starts from the handoff record. A session already closed keeps its closed mark; only the id is dropped.
func (m *Manager) CloseFresh(agent string, st SessionStatus, o CloseOpts) (ok bool, said string, err error) {
	defer catch(&err)
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return false, addr.Ref(agent) + " has never been started", nil
	}
	closed := row.Closed()
	if closed {
		held, why, err := m.holdClosed(agent, st, o)
		if err != nil || why != "" {
			return false, why, err
		}
		defer held.release()
		row, st, closed = held.row, held.st, held.row.Closed()
		if !closed {
			held.release()
		}
	}
	if !closed {
		o.Discard = true
		ok, said, err = m.CloseAgent(agent, st, o)
		if err != nil || !ok {
			return false, said, err
		}
	} else if row.ResumeSession.String != "" {
		// The session id was the only copy of its context; the record is what a new start is given.
		m.recordUnlessKept(agent, row.ResumeSession.String, "fresh start with no handoff")
	}
	check(sessionstate.ForgetConversation(m.Q, agent))
	was := row.ResumeSession.String
	if was == "" {
		was = st.SessionID
	}
	var sv any
	if was != "" {
		sv = was
	}
	must(db.AddEvent(m.Q, agent, "fresh_close", db.KV{K: "session", V: sv}))
	return true, addr.Ref(agent) + ": closed; its next wake starts a new session, not the old conversation", nil
}

// restartOwed is what a restart that closed this agent still owes it - {by, fresh, cause} - else nil: a level read from the record, so a
// restart whose wake failed is tried again by every tick until a session is up, rather than left to someone noticing a bare shell. Over
// once a wake is recorded after it, or the agent was closed again since.
func (m *Manager) restartOwed(agent string, row *db.AgentState) map[string]any {
	if row == nil || !row.Closed() {
		return nil
	}
	end := must(sessionstate.CurrentEnd(m.Q, agent))
	if end == nil || end.Step != "starting" || end.Start == "" {
		return nil
	}
	var payload map[string]any
	check(json.Unmarshal([]byte(end.Start), &payload))
	return payload
}

// moveOwed is the account a person moved this closed agent to - {to, by} - else nil: owed to the wake that ends this close. Over once a
// wake is recorded after it, or once the agent was closed again since: some starts record no wake (a trust screen, a hand relaunch), and
// their close is.
func (m *Manager) moveOwed(agent string, row *db.AgentState) map[string]any {
	if row == nil || !row.Closed() {
		return nil
	}
	end := must(sessionstate.CurrentEnd(m.Q, agent))
	if end == nil || end.Step != "starting" || end.NextAccount == "" {
		return nil
	}
	return map[string]any{"to": end.NextAccount, "by": end.AskedBy}
}

func must3[A, B, C any](a A, b B, c C, err error) (A, B, C) {
	check(err)
	return a, b, c
}

// RestartRetryWait is the seconds before the next try of a restart owed, as its stop record's backoff says: 0 when it has none or the
// try is due.
func (m *Manager) RestartRetryWait(agent string, row *db.AgentState, now int64) (wait int64, err error) {
	if row == nil || !row.StopKind.Valid || !row.StopRetryAt.Valid {
		return 0, nil
	}
	return max(0, row.StopRetryAt.Int64-now), nil
}

// RestartRetryNote is what a screen says beside an agent that is not running and is being started again: that a restart is under way, or
// that it is retrying after a try that failed, why, and which try it is. "" when it has neither. A stop that asks for a person has its card
// instead.
func (m *Manager) RestartRetryNote(agent string, row *db.AgentState) (note string, err error) {
	defer catch(&err)
	if row == nil {
		return "", nil
	}
	retrying := stoppedAs(row, verdict.StuckStart) || stoppedAs(row, verdict.StuckWake)
	if retrying && !row.StopNeeded() {
		why := row.StopFactsMap()["why"]
		if why == "" {
			why = "it did not start"
		}
		return fmt.Sprintf("Retrying (%d/%d): %s", row.StopTries, verdict.MaxTries, why), nil
	}
	if m.restartOwed(agent, row) != nil {
		if said := m.runnerWait(agent); said != "" { // the restart cannot start until that Mac answers: say so, not that it is under way
			return said, nil
		}
		return "restarting", nil
	}
	return "", nil
}

// Compact is session.compact: the handoff a full context runs, asked for by a person. It writes the ask and returns; the tick fires it
// once the turn under way has ended (note, record, a fresh session), and
// closed agent has no session to write a note: it starts fresh from its record at once.
func (m *Manager) Compact(agent string, st SessionStatus, by string) (ok bool, said string, err error) {
	defer catch(&err)
	if by == "" {
		by = must(addr.OwnerOf(m.Q, agent))
	}
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return false, "it has never been started", nil
	}
	if row.Closed() {
		cause := states.CompactAskedKind
		// Full by its session, or already handed off as full, which lets the session's id go.
		session := row.ResumeSession.String
		if m.wakeCause(agent, row, "") == "context_full" || session != "" && m.Handoff.ContextFull(m.Q, agent, session) {
			cause = "context_full"
		}
		return m.RestartAgent(agent, st, RestartOpts{Fresh: true, By: by, Cause: cause})
	}
	if row.State == states.Handoff {
		return false, "it is mid-handoff", nil
	}
	must(db.AddEvent(m.Q, agent, states.CompactAskedKind, db.KV{K: "by", V: by}))
	return true, "it hands off and starts fresh once its turn ends", nil
}

// RestartOpts say how a restart goes.
type RestartOpts struct {
	Fresh, Force bool
	Person       bool // a person asked: subagents running past the turn do not refuse it
	ColdByPolicy bool // once the prompt cache has expired, start as any cold wake does instead of insisting on the resume
	By           string
	Applying     []string
	Cause        string
	// Quiet is a restart nobody asked for the agent to hear of: the resumed session is given no line about it, so it starts no turn, and
	// it is refused while a wake would wait or move the agent, which starts one.
	Quiet bool
	// ExpectedStop confines a restart from a stopped-agent card to the session that card named.
	ExpectedStop *db.AgentState
}

// RestartAgent ends this agent's session and starts it again at once, in a new terminal: the close and the wake, nothing of its own.
// By default it resumes the same conversation, whatever its prompt cache says, so it picks up the launch flags (model, permissions and the
// like) but not the prompt parts, which claude keeps from the conversation's start (PromptParts); Fresh starts a new one from the
// handoff record. A working agent is refused unless Force, which closes it as any close does (the handoff record first, the end once
// its turn has ended) and so waits for that turn. Work queued for it is the resume's first prompt, after the line that says it
// was restarted, by By.
func (m *Manager) RestartAgent(agent string, st SessionStatus, o RestartOpts) (ok bool, said string, err error) {
	defer catch(&err)
	if o.By == "" {
		o.By = must(addr.OwnerOf(m.Q, agent))
	}
	if o.Cause == "" {
		o.Cause = "restart"
	}
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return false, "it has never been started", nil
	}
	if o.ExpectedStop != nil && !sameStoppedSession(row, o.ExpectedStop) {
		return false, "the stopped session changed; try again", nil
	}
	if m.stillEnding(agent) {
		restart := &owedRestart{Quiet: o.Quiet, By: o.By, Fresh: o.Fresh, Cause: o.Cause, Applying: o.Applying, ColdByPolicy: o.ColdByPolicy}
		m.askClosingEnd(agent, st, restart)
		return false, "its last session is still ending; it is started again once that session ends", nil
	}
	if m.leaveGoneSession(agent, st, goneOpts{ClearTask: true}) { // its machine cannot be asked to end it: this is where it starts again
		row = must(db.GetAgentState(m.Q, agent))
	}
	live := !row.Closed()
	if live && row.State == states.Handoff {
		return false, "it is mid-handoff", nil
	}
	if live && m.agentState(agent).Busy() && !o.Force {
		return false, "it is mid-turn (--force waits for the turn to end first)", nil
	}
	if why := m.restartHeld(agent); live && why != "" {
		return false, why, nil
	}
	if why := m.quietHeld(agent, row); live && o.Quiet && why != "" {
		return false, why, nil
	}
	restart := &owedRestart{Quiet: o.Quiet, By: o.By, Fresh: o.Fresh, Cause: o.Cause, Applying: o.Applying, ColdByPolicy: o.ColdByPolicy}
	ending := m.stillEnding(agent) // the close keeps the restart for when that session is gone, whatever the row says
	if !live && !ending && row.Terminal.String != "" {
		if why := m.closeDrawnForRestart(agent, st, restart, o.ExpectedStop); why != "" {
			return false, why, nil
		}
	}
	if live || o.Fresh || ending {
		c := CloseOpts{Force: o.Force, StopSubagents: o.Person, Person: o.Person, Discard: o.Fresh, restart: restart, expectedStop: o.ExpectedStop}
		if o.Fresh && !ending {
			ok, said, err = m.CloseFresh(agent, st, c)
		} else {
			ok, said, err = m.CloseAgent(agent, st, c)
		}
		if err != nil || !ok {
			return false, said, err
		}
	}
	if !live {
		m.oweRestart(agent, restart)
	}
	ok, why, err := m.WakeAgent(agent, WakeOpts{Force: true, Warm: !o.Fresh, Cause: o.Cause, RestartedBy: o.By, Quiet: o.Quiet, Applying: o.Applying})
	if err != nil {
		return false, "", err
	}
	if !ok {
		return false, "it was closed but not started again - " + why, nil
	}
	how := ", resuming its conversation"
	if o.Fresh {
		how = " as a new conversation"
	}
	return true, addr.Ref(agent) + ": restarted" + how, nil
}

func (m *Manager) closeDrawnForRestart(agent string, st SessionStatus, restart *owedRestart, expectedStop *db.AgentState) string {
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return TypingElsewhere + "; not restarting"
	}
	defer release()
	if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
		if err != nil {
			return err.Error()
		}
		return why
	}
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil || !row.Closed() {
		return "its session changed; not restarting"
	}
	if expectedStop != nil && !sameStoppedSession(row, expectedStop) {
		return "the stopped session changed; try again"
	}
	handle := row.Terminal.String
	if handle == "" || !m.Delivery.SessionStillDrawn(handle) && (expectedStop == nil || !m.sessionAlive(agent)) {
		return ""
	}
	if expectedStop != nil {
		if st.SessionID == "" {
			return "no session id on record; not closing"
		}
		if why, _ := m.endHeld(agent, CloseOpts{Person: true, StopSubagents: true}); why != "" {
			return why
		}
		if !sameStoppedSession(must(db.GetAgentState(m.Q, agent)), expectedStop) {
			return "the stopped session changed; try again"
		}
	}
	if _, _, onRunner := term.OnRunner(handle); !onRunner || expectedStop != nil {
		resume := row.ResumeSession.String
		if expectedStop != nil {
			resume = st.SessionID
		}
		if ok, why := m.endSession(agent, resume, st, restart); !ok {
			return why
		}
		return ""
	}
	if why := m.closePane(agent, handle); why != "terminal closed" {
		return why
	}
	return ""
}

// quietHeld is why the session the agent runs could not be resumed where it is: its workspace is at its cap, or its account cannot take
// it. "" when it can.
func (m *Manager) quietHeld(agent string, row *db.AgentState) string {
	if w := m.Launch.WorkspaceWait(m.Q, agent); w != nil {
		return m.Launch.DescribeWakeWait(w)
	}
	if own := row.Account.String; own != "" {
		if v := m.Launch.CanChoose(agent, own); !v.OK {
			return m.name(own) + " " + v.Why
		}
	}
	return ""
}

// restartHeld is why a restart leaves the session that runs: the agent's machine could not start the next one. "" when it can.
func (m *Manager) restartHeld(agent string) string {
	if m.CannotStart == nil {
		return ""
	}
	if why := m.CannotStart(agent); !why.None() {
		return why.Clause() + "; not ending a session that could not start again"
	}
	return ""
}

// RestartHung restarts an agent whose turn is hung without waiting for that turn, which a forced RestartAgent does: its session is ended
// past the guards of a close, and woken in a new terminal - resuming its conversation, or with fresh a new one from its handoff record
// (CloseFresh). The wake is owed until a session is up, as any restart's is.
func (m *Manager) RestartHung(agent string, st SessionStatus, fresh bool, by, cause string) (ok bool, said string, err error) {
	defer catch(&err)
	if m.leaveGoneSession(agent, st, goneOpts{ClearTask: true}) {
		return m.RestartAgent(agent, st, RestartOpts{Fresh: fresh, By: by, Cause: cause})
	}
	if why := m.restartHeld(agent); why != "" {
		return false, why, nil
	}
	restart := &owedRestart{By: by, Fresh: fresh, Cause: cause}
	release, mine := m.Typing.TakeTerminal(agent) // until its session is gone, so no start takes it for an agent without one
	if !mine {
		return false, TypingElsewhere + "; not restarting", nil
	}
	ok, said = func() (bool, string) {
		defer release()
		wake := must(db.WakeLaunchOf(m.Q, agent))
		if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
			check(err)
			return false, why
		}
		if wake != nil {
			st = m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
		}
		kept := must(db.GetHandoff(m.Q, agent)) != ""
		if fresh {
			m.recordUnlessKept(agent, st.SessionID, "fresh start with no handoff")
		}
		ok, why := m.endSession(agent, ifTrue(!fresh, st.SessionID), st, restart)
		if !ok && fresh && !kept && !m.stillEnding(agent) {
			check(db.ClearHandoff(m.Q, agent))
		}
		return ok, why
	}()
	if !ok {
		return false, said, nil
	}
	if fresh {
		if ok, said, err := m.CloseFresh(agent, st, CloseOpts{}); err != nil || !ok {
			return false, said, err
		}
	}
	m.oweRestart(agent, restart)
	ok, why, err := m.WakeAgent(agent, WakeOpts{Force: true, Warm: !fresh, Cause: cause, RestartedBy: by})
	if err != nil || !ok {
		return false, "its terminal was closed but it was not started again - " + why, err
	}
	how := ", resuming its conversation"
	if fresh {
		how = " as a new conversation"
	}
	return true, addr.Ref(agent) + ": its hung turn was ended and it was restarted in a new terminal" + how, nil
}

func (m *Manager) closeAgent(agent string, st SessionStatus, o CloseOpts) (bool, string, CloseCause) {
	row := must(db.GetAgentState(m.Q, agent))
	if o.expectedStop != nil && !sameStoppedSession(row, o.expectedStop) {
		return false, "the stopped session changed; try again", CloseFailed
	}
	midTurn := m.agentState(agent).Busy()
	if handoff := row != nil && row.State == states.Handoff; handoff && !o.Person || midTurn && !o.Force {
		// ShouldClose refuses these, and every path that closes on a schedule goes through it - but a human's key does not, and a turn
		// can start between the moment they press it and the moment they confirm. Closing then throws away work nothing has recorded.
		// A handoff calls endSession itself: it has already recorded the work, and needs the session gone to start the next one
		// somewhere else. Force is a restart's own call for a working agent.
		doing := "mid-turn"
		if handoff {
			doing = "mid-handoff"
		}
		return false, fmt.Sprintf("%s is %s; not closing a session mid-work", agent, doing), CloseWorking
	}
	if midTurn {
		// Only a forced restart gets here: its handoff record is taken below, after the turn, so the turn's last work is in it.
		if !m.waitIdle(must(db.Terminal(m.Q, agent))) {
			return false, "it is still mid-turn after waiting for it to finish; not closing", CloseWorking
		}
	}
	if st.SessionID == "" && !o.Discard {
		// Closing is only cheap because waking resumes the same session. With no id to come back to, closing is just throwing the context
		// away - which --fresh asks for, and is the one way out of a live session whose id was never recorded.
		return false, "no session id on record; not closing (a fresh restart from its menu in the app starts a new conversation from its handoff)", CloseNoSessionID
	}
	// A record already waiting is the park's, and names the session from before its /clear: this close must neither replace it nor, if
	// it fails, delete it. One it takes itself is kept only whole - a wake that moves elsewhere drops the resume id, the only complete
	// copy of the context.
	wrote := ""
	if row != nil && must(db.GetHandoff(m.Q, agent)) == "" {
		var kept bool
		wrote, kept = m.captureForClose(agent, row.Terminal.String)
		if !kept {
			return false, "the session changed while recording its handoff; try again", CloseWorking
		}
	}
	why, cause := m.endHeld(agent, o) // asked last, as a turn can start while the record is taken
	if why == "" && o.expectedStop != nil && !sameStoppedSession(must(db.GetAgentState(m.Q, agent)), o.expectedStop) {
		why = "the stopped session changed; try again"
	}
	ok := false
	if why == "" {
		ok, why = m.endSession(agent, ifTrue(!o.Discard, st.SessionID), st, o.restart)
	}
	if !ok && wrote != "" && !m.stillEnding(agent) {
		check(db.ClearHandoff(m.Q, agent))
	}
	if ok {
		if wrote != "" {
			if err := m.Handoff.Archive(m.Q, agent, wrote); err != nil {
				m.Log("  %s: handoff record not archived: %v", agent, err)
			}
		}
		m.Handoff.ClearNote(m.Q, agent)
	}
	return ok, why, cause
}

func (m *Manager) captureForClose(agent, terminal string) (string, bool) {
	mark := must(db.EventMark(m.Q))
	text, missing, ask, err := m.Handoff.CaptureForEnd(m.Q, agent, "")
	check(err)
	if len(missing) != 0 {
		return "", true
	}
	kept, err := observed(m.Q, agent, terminal, mark, func(q db.Q) error { return m.Handoff.Keep(q, agent, text, ask) })
	check(err)
	if !kept {
		return "", false
	}
	if err := m.Handoff.Flush(agent); err != nil {
		m.Log("  %s: recent memory was not brought from its runner: %v", agent, err)
	}
	return text, true
}

// bgMayEnd is whether a close may end the agent's background work: it is stale and the founder was told, or it is the agent's subagents
// and a person restarts it.
func (m *Manager) bgMayEnd(agent string, now int64, o CloseOpts) bool {
	return must(m.Delivery.BgMayStop(m.Q, agent, now)) || o.StopSubagents && m.Delivery.SubagentWait(agent, now) != ""
}

// endHeld is why a close leaves the agent's session running now, and its cause; "" when it may end it: a turn that has not ended, a dialog waiting on a
// person, or background work that is not ours to stop. A screen that cannot be read counts as a dialog unless the session itself says it
// is idle.
func (m *Manager) endHeld(agent string, o CloseOpts) (string, CloseCause) {
	handle := must(db.Terminal(m.Q, agent))
	if handle == "" || !m.sessionAlive(agent) {
		return "", CloseFailed // nothing to hold: endSession says so
	}
	idle := m.agentState(agent).Typeable()
	if !idle && !m.Term.WaitIdle(handle) {
		return "its turn was not seen to end; not closing", CloseWorking
	}
	if d := m.Term.DialogUp(handle); d != nil && (!idle || d.Kind != term.Unreadable) && (!o.Person || d.Kind != term.Unreadable) {
		return d.Reason() + "; not ending the session under it", CloseDialog
	}
	now := m.now()
	running, _ := m.Term.BackgroundWork(handle)
	if running != "" && !m.bgMayEnd(agent, now, o) {
		return fmt.Sprintf("background work is running (%s); not closing", running), CloseBackground
	}
	if running != "" && must(m.Delivery.BgOwesNothing(m.Q, agent)) {
		m.noteAbandoned(agent, now)
	}
	return "", CloseFailed
}

// LetGo closes a closed agent's terminal on the machine its last session ran on, as its workspace moves to another, so its next
// session starts wherever placement puts it; the conversation it would resume is kept until ForgetConversation. A session still open
// is not touched: ok false.
func (m *Manager) LetGo(agent string) (ok bool, said string, err error) {
	defer catch(&err)
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return true, addr.Ref(agent) + ": never started", nil
	}
	handle, open := row.Session()
	if open {
		return false, addr.Ref(agent) + ": its session is still open", nil
	}
	if handle != "" {
		if said := m.closePane(agent, handle); said != "terminal closed" {
			return false, addr.Ref(agent) + ": " + said, nil
		}
	}
	return true, addr.Ref(agent) + ": let go", nil
}

// ForgetConversation drops the conversation a closed agent would resume, kept on a machine its next session will not run on: that
// session starts from the handoff record taken from it.
func (m *Manager) ForgetConversation(agent string) (err error) {
	defer catch(&err)
	if row := must(db.GetAgentState(m.Q, agent)); row != nil && row.ResumeSession.String != "" {
		m.freshFrom(agent, row.ResumeSession.String)
	}
	return nil
}

// closePane closes the shell a session that ended by itself left behind. The handle is dropped only once the host has closed the pane, and the
// worktree stays on the row, where the wake starts it again. A pane that stays is only a shell: the next wake types into it as before,
// and the sweep drops the handle if it is gone anyway.
func (m *Manager) closePane(agent, handle string) string {
	ok, why := m.Term.CloseTerminal(handle)
	if !ok {
		m.Log("  %s: session closed but its terminal was not: %s", agent, why)
		return "terminal kept (" + why + ")"
	}
	wt := ""
	if row := must(db.GetAgentState(m.Q, agent)); row != nil {
		wt = row.Worktree.String
	}
	check(sessionstate.Terminal(m.Q, agent, "", wt))
	must(db.AddEvent(m.Q, agent, "terminal_closed", db.KV{K: "handle", V: handle}))
	m.Log("  %s: terminal closed", agent)
	return "terminal closed"
}
