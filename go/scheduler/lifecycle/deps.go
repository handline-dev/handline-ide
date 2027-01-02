package lifecycle

import (
	"sync"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// Waits the lifecycle runs on.
const (
	WakeSessionTimeoutS = 15
)

// TableRetryPauses are the pauses between reads of a process table that missed: a session just ended leaves the table while it is
// read, which is the moment a restart reads it.
var TableRetryPauses = []time.Duration{300 * time.Millisecond, 700 * time.Millisecond}

// WakeBackoffS is the pause after the first, second and later failed wakes of a restart owed.
var WakeBackoffS = []int64{10, 30, 90}

// Delivery is the delivery layer as the lifecycle uses it; *supervisor.Env satisfies it.
type Delivery interface {
	BgHolds(q db.Q, agent string, now int64) (bool, error)
	IdleSince(q db.Q, agent string) (int64, bool, error)
	BgOwesNothing(q db.Q, agent string) (bool, error)
	// BgSince is when the agent's current stretch of background work began; ok false when it runs none.
	BgSince(q db.Q, agent string) (int64, bool, error)
	BgMayStop(q db.Q, agent string, now int64) (bool, error)
	// SubagentWait is why the agent takes no new task: its own subagents run past its turn; "" when none do.
	SubagentWait(agent string, now int64) string
	BgToldAt(q db.Q, agent string) (int64, error)
	BgSilentS(q db.Q, agent string, now int64) (int64, bool, error)
	HeadTaskBlocked(q db.Q, agent string, head *db.Request) (bool, error)
	EffectiveHead(q db.Q, agent string) (*db.Request, error)
	ForgottenResolve(q db.Q, agent string, row *db.AgentState, now int64) (*supervisor.Forgotten, error)
	SessionChanged(q db.Q, agent string) (bool, error)
	SessionStillDrawn(handle string) bool
	SessionOnScreen(handle string) (bool, bool)
	WaitForSession(agent string, timeoutS int, promptFile string) bool
	SelectWake(q db.Q, agent string) (*supervisor.WakeSelection, error)
	WakeText(q db.Q, agent string, selection *supervisor.WakeSelection) (string, error)
	RecordWakeTold(q db.Q, agent string, request int64, session string) error
	WakeShown(q db.Q, request int64, session, account string) (bool, error)
	// BranchWait is why the task at the head of the agent's queue waits for its branch to reach the machine it runs on; "" when it does not.
	BranchWait(q db.Q, agent string) string
}

// HandoffPort is the handoff record, the handoff note and the prompt cache's clock as the lifecycle uses them.
type HandoffPort interface {
	// CaptureForEnd reads a record and the note ask it used without writing either.
	CaptureForEnd(q db.Q, agent, closedSession string) (text string, missing []string, ask int64, err error)
	// Keep writes a captured record and conditionally clears its ask in the supplied transaction.
	Keep(q db.Q, agent, text string, ask int64) error
	// Flush brings the runner's recent memory after the record is committed.
	Flush(agent string) error
	// Record takes and keeps the handoff record for a session; the gaps it could not read. closedSession names the session of a
	// closed agent, "" for the live one.
	Record(q db.Q, agent, closedSession string) (gaps []string, err error)
	// PreviousSession is the agent's previous session and its transcript's path ("" when none).
	PreviousSession(q db.Q, agent, account string) (session, path string)
	RequestLine(q db.Q, agent string) string
	// MovePlan is the account a pinned agent can start fresh on, and why not when there is none (starting: a wake asks, so work is
	// waiting); BackingOff says a move was tried too lately.
	MovePlan(q db.Q, agent, kind string, starting bool) (account, why string)
	BackingOff(q db.Q, agent string) bool
	// AnsweredTurn: the agent has answered the ask for its handoff note, restarting its idle clock.
	AnsweredTurn(q db.Q, agent string) bool
	// CacheClock is when the session last answered and how long its prompt cache lives; ok false when the transcript gives no clock.
	CacheClock(q db.Q, agent, session string) (at, ttl int64, ttlKnown, ok bool)
	CacheMargin(ttl int64) int64
	// ContextUsed is how many tokens the session's context held at its last reply; ok false when its transcript gives none.
	ContextUsed(q db.Q, agent, session string) (tokens int64, ok bool)
	// ContextFull: the session's context is at or over the agent's context limit; false when it cannot be read.
	ContextFull(q db.Q, agent, session string) bool
	ClearNote(q db.Q, agent string)
	// Archive keeps a record the agent's note went into, before the note is cleared.
	Archive(q db.Q, agent, text string) error
}

// Terminal is the terminal host as the lifecycle uses it: its screen reads, closing a terminal with its session, and relaunching.
type Terminal interface {
	Available() bool
	WaitIdle(handle string) bool
	WaitDrawn(handle string) bool
	ScreenBlocker(handle string) *term.Blocker
	BackgroundWork(handle string) (running string, known bool)
	TrustPromptShowing(handle string) bool
	TrustPromptFolder(handle string) string
	// DialogUp is the dialog at handle that waits on a person, of kind Unreadable when the screen cannot be read.
	DialogUp(handle string) *term.Blocker
	CloseTerminal(handle string) (bool, string)
	Relaunch(handle, cmd string, started func() bool) (bool, string)
	// DriverScope holds one driver lookup for the calls made inside it; the returned func ends it.
	DriverScope() func()
}

// Launch is what a wake launches and where it can.
type Launch interface {
	// WakeWait is why the account a wake would land on is full, nil when it has room.
	WakeWait(q db.Q, agent string, row *db.AgentState) *WakeWait
	// WorkspaceWait is the hold of the agent's workspace at its agent_cap, nil when it has room.
	WorkspaceWait(q db.Q, agent string) *WakeWait
	DescribeWakeWait(w *WakeWait) string
	// CommandFor is the launch command for a wake; account "" for the agent's own.
	CommandFor(agent, account, why, by string) (string, error)
	ChooseAccount(q db.Q, agent string) bool
	// SignedOut is the sign-in a launch of agent on acct waits for, "" when none.
	SignedOut(agent, acct string) string
	// AccountFor is the account this launch would run on, "" for none; resuming goes back to the recorded one.
	AccountFor(q db.Q, agent string, resuming bool) string
	// Placing holds every other placement off until the returned func is called: the choice and its wake_reserved are one step.
	Placing() func()
	NoRoom(agent string) string
	// CanChoose is canTake for an account a person chose knowing it has little room: only its wall is tested.
	CanChoose(agent, acct string) Verdict
	// CanChooseModel is CanChoose of the agent once it runs model, a model of acct's tool; "" asks for one when acct is another tool's.
	CanChooseModel(agent, acct, model string, was *RunsAs) Verdict
	// ModelRefusal is why no account here can run the agent's configured model, "" when one can or something else stops it.
	ModelRefusal(agent string) string
	// Place is the account agent goes on, the one ranking, with the accounts this attempt found failing in exclude (name -> why); the
	// second result says why none can take it.
	Place(agent string, exclude map[string]string, by Asker) (account, why string)
	// PlaceFit is Place held to an account a new start fits on: a usage move does not go where it would not last.
	PlaceFit(agent string, exclude map[string]string) (account, why string)
	// Closest is, when no account has room, the account a person may still switch to: Place's ranking over those with no wall and not paused.
	Closest(agent string, exclude map[string]string) string
	// FullWait is acct's limit as it holds agent, the full window that lifts last; nil when no window is full.
	FullWait(agent, acct string) *WakeWait
	// LimitChoices is what an agent at a usage limit can do (Launcher.LimitChoices).
	LimitChoices(agent string, exclude map[string]string, noSwitch bool) LimitChoices
	// WorthRepick is whether agent's cold wake should land on to instead of own, its own account: to's week gap beats own's by
	// usage.RepickGain points per hour, or own's cannot be read.
	WorthRepick(agent, own, to string) bool
	// Standing is where acct stands for agent's start, agent's own load left out (usage.Standing).
	Standing(agent, acct string) usage.Standing
	// ManualSplit is account_split manual for agent: the daemon moves it off no account (a person's move still goes).
	ManualSplit(agent string) bool
	// HeldByVendor is whether agent's vendor's terms are why it is held, not account_split manual.
	HeldByVendor(agent string) bool
	// AccountUsage is the account's usage as a launch reads it.
	AccountUsage(acct string) AccountStatus
	// AccountLabel is the account's name as a person sees it, the key when it has none.
	AccountLabel(acct string) string
}

// Spawner starts an agent in a worktree.
type Spawner interface {
	// WorktreePath is the worktree if it still exists, "" otherwise.
	WorktreePath(worktree string) string
	StartIn(agent, worktree, cmd string) (bool, string, error)
	// Trust marks worktree trusted for agent's vendor before a launch there.
	Trust(agent, worktree string)
	SpawnWith(agent, repo string, o SpawnOpts) (bool, string, error)
}

// AgentsPort is the team's agents, their folder trust and the usage measure as the lifecycle reads them.
type AgentsPort interface {
	RepoOf(agent string) string
	// ReadConfig fails for an agent row that will not read.
	ReadConfig(agent string) error
	CurrentAccount(q db.Q, agent string) string
	MeasureBegin(q db.Q, agent, account string)
	RaiseDecision(q db.Q, agent, text, reason string) error
	VendorName(agent string) string
}

// SessionStatus is the status file's reading of an agent's session.
type SessionStatus struct {
	SessionID string
	CtxPct    any // nil when unknown
}

// StatusPort reads it.
type StatusPort interface {
	ReadForAgent(agent, account string) SessionStatus
}

// Observer reads the process table: the agents with a running session and its pid; ok false when the table could not be read.
type Observer interface {
	LiveSessions() (map[string]int, bool)
}

// Typing is the terminal lock.
type Typing interface {
	// TakeTerminal is the right to type at agent, nil-release false when someone else holds it.
	TakeTerminal(agent string) (release func(), ok bool)
}

// Desks is the worktree pool as a start and a wake use it (worktreepool.Pool.TakeFrom; base "" is the repo's default branch), and
// the agent's own desk in each other folder of its workspace (TakeBeside).
type Desks interface {
	TakeFrom(agent, repo, base string) (worktreepool.Taken, string, error)
	TakeAt(agent, repo string, pin worktreepool.PinAt) (worktreepool.Taken, string, error)
	TakeBeside(agent, repo, branch string) (worktreepool.Taken, string, error)
	// Missing is whether repo is not on the machine of agent's project now.
	Missing(agent, repo string) bool
}

// Manager is the session lifecycle: closing and waking an agent's session, and the folder-trust prompt a wake can meet.
type Manager struct {
	Q      db.Q
	Home   string
	Log    func(format string, args ...any)
	Roster *team.Roster

	Delivery Delivery
	Handoff  HandoffPort
	Term     Terminal
	Launch   Launch
	Spawn    Spawner
	// Runners is the runner Macs a closed agent's terminal may be on; nil is none.
	Runners RunnersPort
	Agents  AgentsPort
	Status  StatusPort
	Observe Observer
	Typing  Typing
	// TermRun is the terminal agents' sessions as their session files report them; nil keeps a handoff from finding one.
	TermRun TermSessions
	// Desks is the project's worktree pool (worktreepool.Pool): a start or a closed agent's wake takes a desk there. nil keeps each agent
	// in the worktree its row records.
	Desks Desks

	// OnLaunch is told each time a wake's launch has begun (NoteLaunch); nil tells no one.
	OnLaunch func(agent string)
	// RefreshView stores the agent's view now, so a step that passes inside one tick is still seen; nil leaves it to the tick.
	RefreshView func(agent string)
	// OnStartStall is told once, when starts for waiting work have failed often enough to stall the agent, with the last one's reason.
	OnStartStall func(q db.Q, agent, why string)
	// WhatChanged is what the next launch's settings change from the session before, as a person reads it ("model changed (opus-5-5 ->
	// sonnet-5-5)"), for a restart's first line; nil or "" says nothing.
	WhatChanged func(agent string) string
	// ToolMoved is the tool (vendor) of the account agent's last session ran on and its own tool now, when the two differ: a tool change
	// since, so its next session starts fresh on the new tool; "" and "" when they do not. nil says none.
	ToolMoved func(agent string) (from, to string)
	// LoadHeld is every reason the start gate (the pause, then the agent's machine) holds the daemon's own start of an agent, none when
	// nothing does (loadgate); nil holds nothing.
	LoadHeld func(agent string) hold.List
	// CannotStart is why agent's machine can start no session of its now, whatever its load (it is offline, its workspace is moving):
	// a restart does not end the one that runs. None when it can; nil holds nothing.
	CannotStart func(agent string) hold.Reason
	// Refuses is why agent's machine would open no session for it now (placement.Placer.Refuses); nil refuses none.
	Refuses func(agent string) hold.Reason
	// ConversationElsewhere is whether agent's next session opens on a machine other than the one its last conversation ran on, which has
	// no copy of it: the wake starts fresh from the handoff record. nil is never.
	ConversationElsewhere func(agent string) bool
	// Relocates is whether agent's open session is on a machine its task may not start on (placement.Placer.Relocates); nil is never.
	Relocates func(agent string) bool
	// PassLoad lets agent's next session past its machine's CPU limit (loadgate.Gate.Pass), so the launch keeps a start's choice to go
	// past it: a person's message is marked delivered before its terminal opens, and the machine asked then sees none waiting; nil passes
	// nothing.
	PassLoad func(agent string)
	// LoadPassed is whether agent holds a pass already (a person's force start), which a start leaves in place; nil is never.
	LoadPassed func(agent string) bool
	// UnpassLoad takes back a pass PassLoad gave (loadgate.Gate.Unpass); nil takes back nothing.
	UnpassLoad func(agent string)
	// FreshOwed is whether agent's wake starts a new session rather than resume the one that closed its last task (tick.FreshOwed);
	// cacheGone is whether that session's prompt cache has run out. Nil is never.
	FreshOwed func(q db.Q, agent string, cacheGone bool, largeContext func() bool) (bool, error)

	Locks         *AgentLocks // shared with Spawns, so a spawn and a wake take the same lock; made on first use when nil
	once          sync.Once
	closePark     func(sessionstate.End) parkPlan
	closeParkIn   func(db.Q, sessionstate.End, parkPlan) error
	applyEndModel func(db.Q, string, string, string) ([]sessionstate.EndModelChange, string, error)

	Now   func() int64
	Sleep func(time.Duration)
}

// waitIfHeld is why, unless a condition holds agent's start now: a start that failed on the way there (its machine went down after it
// was asked, the launch was refused for want of an account) is a wait on that condition, which the next tick reads again, not a failed
// start that stalls the agent. The condition's own reason, in its words, replaces why.
func (m *Manager) waitIfHeld(agent, why string) string {
	if hold.Waiting(why) {
		return why
	}
	if m.CannotStart != nil {
		if r := m.CannotStart(agent); !r.None() {
			return r.Text()
		}
	}
	if m.refusedForAccount(agent) {
		return hold.Reason{Kind: hold.NoAccount, Cause: "no account can take it now"}.Text()
	}
	return why
}

// lastRefusal is the id and reason of agent's latest refused launch, 0 and "" when none was.
func (m *Manager) lastRefusal(agent string) (int64, string) {
	id, payload, ok := must3(db.LastEvent(m.Q, agent, LaunchRefusedKind))
	if !ok {
		return 0, ""
	}
	why, _ := payload["why"].(string)
	return id, why
}

// refusedForAccount is whether the launch just tried was refused for want of an account (launch_refused with no_account, within the minute).
func (m *Manager) refusedForAccount(agent string) bool {
	at, ok, err := db.LastEventTS(m.Q, agent, LaunchRefusedKind)
	if err != nil || !ok || m.now()-at > 60 {
		return false
	}
	_, payload, ok, err := db.LastEvent(m.Q, agent, LaunchRefusedKind)
	refused, _ := payload["no_account"].(bool)
	return err == nil && ok && refused
}

func (m *Manager) stop(agent string, c sessionstate.Cause) (row *db.AgentState, raised bool) {
	row, raised = must2(sessionstate.Failed(m.Q, agent, c))
	if m.RefreshView != nil {
		m.RefreshView(agent)
	}
	return row, raised
}

func (m *Manager) now() int64 {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now().Unix()
}

func (m *Manager) sleep(d time.Duration) {
	if m.Sleep != nil {
		m.Sleep(d)
		return
	}
	time.Sleep(d)
}

var _ Delivery = (*supervisor.Env)(nil)

// loadHeld is why the start gate holds a start of agent the daemon makes on its own, "" when nothing does (Holds). A person's message
// passes the gate for the launch whatever the load reads now (passLoad), as placement reads the load again later and it may have risen;
// the pass of a hold is recorded once for that message (load_limit_passed); a pass of the founder's pause records nothing. done ends
// the pass, once the start is over.
func (m *Manager) loadHeld(agent string) (why string, done func()) {
	if m.LoadHeld == nil {
		return "", func() {}
	}
	held := m.LoadHeld(agent)
	why = held.Text()
	head := m.personHead(agent)
	if held.HoldsAll() {
		return why, func() {}
	}
	if head == nil {
		if must(db.PersonMovedUnstarted(m.Q, agent)) {
			return "", m.passLoad(agent)
		}
		return why, func() {}
	}
	done = m.passLoad(agent)
	if first := held.First(); !first.None() && !first.IsPause() && !must(db.RequestHasEvent(m.Q, "load_limit_passed", head.ID)) {
		must(db.AddEvent(m.Q, agent, "load_limit_passed", db.KV{K: "held", V: why}, db.KV{K: "request_id", V: head.ID}))
	}
	return "", done
}

// passLoad carries a start's choice to go past its machine's CPU limit to the launch: placement lets a start past the limit only on this
// pass (loadgate.Gate.Pass), so the start decides once and the launch keeps it. The pass is for this start alone: done takes it back
// once the start has opened its terminal or given up, so the daemon's own holds apply to the agent again; a pass a force start gave stays.
func (m *Manager) passLoad(agent string) (done func()) {
	if m.PassLoad == nil || (m.LoadPassed != nil && m.LoadPassed(agent)) {
		return func() {}
	}
	m.PassLoad(agent)
	return func() {
		if m.UnpassLoad != nil {
			m.UnpassLoad(agent)
		}
	}
}

// Holds is whether the hold why (the load, the founder's pause, no machine that can take it; "" for none) holds a start of agent: held is
// why when it does, "" when it does not, with the person's message that passes it. A person's message passes the load and the pause, never
// a machine that cannot run it, as nothing could run a person's turn there either. It writes nothing: the agent view asks it too.
func (m *Manager) Holds(agent string, why hold.List) (held hold.List, err error) {
	defer catch(&err)
	held, _ = m.holds(agent, why)
	return held, nil
}

func (m *Manager) holds(agent string, why hold.List) (held hold.List, passes *db.Request) {
	if len(why) == 0 {
		return nil, nil
	}
	head := m.personHead(agent)
	if head == nil || why.HoldsAll() {
		return why, nil
	}
	return nil, head
}

// RunnersPort is what a wake asks of the runner Macs (nodes.Registry).
type RunnersPort interface {
	// WaitFor is why a wake waits for node before it starts agent there, "" when node can start it now.
	WaitFor(agent, node string) string
	// NodeName is the name of node, "" being this machine.
	NodeName(node string) string
	// Gone is why node cannot run a session now and will not soon (offline for long), "" when it can or is this machine.
	Gone(node string) string
	// DropSession forgets agent's session on node without asking node: its runner is told to end it when it is heard again.
	DropSession(agent, node string) error
}
