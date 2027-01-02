package tick

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrank"
	"github.com/handline/handline/go/kit/hold"
)

// Status is the usage status of one agent's account and session, as the tick judges it. A nil figure is unknown, which is not a
// wall and not zero.
type Status struct {
	ModelID, SessionID, TranscriptPath string
	TrustedCtxUsed                     *int
	TrustedCtxPct                      *int
	ContextWindow                      int64
	ShortTrusted, LongTrusted          *int
	// WeekLine is the percent of its week at which an agent moves off the account (states.WeekLine).
	WeekLine int
}

// AccountReading is which account an agent's usage is landing on and how that is known ("recorded", "reported" or
// "assumed").
type AccountReading struct{ Account, Source string }

// Limit is the usage limit an agent's last turn ended on.
type Limit struct{ Text, Source string }

// Need is whether the agent needs a start or a wake ("start" or "wake"), and the sentence for what is waiting.
type Need struct{ Kind, What string }

// Host is what the tick asks of the machine it runs on: the agents and accounts it knows and the structured sessions it supervises.
type Host interface {
	// Agents is the registered agents, Accounts the registered accounts.
	Agents() []string
	Accounts() []string
	// SessionAlive is whether the agent has a live structured session; SessionIdle whether its S1 state is idle (not running, not
	// requires_action), so a restart will not cut a turn or an open permission prompt short.
	SessionAlive(agent string) bool
	SessionIdle(agent string) bool
	// MidTurn is whether the agent's session is in a turn now.
	MidTurn(agent string) bool
	// RunningAccount is the account the agent's running process spends, "" when the sweep's snapshot has no process for it or its
	// environment cannot be read: "I don't know", which never contradicts anything.
	RunningAccount(agent string) string
}

// Usage is the accounts' usage status, load and cold-start measure as the tick reads them.
type Usage interface {
	AccountReading(q db.Q, agent string) (AccountReading, bool)
	ReadForAgent(agent, acct string) Status
	// Label is the account's name as a person sees it, the key when it has none.
	Label(acct string) string
	// ContextLimit is the agent's context threshold, held to a share of the model's context window.
	ContextLimit(agent, modelID string, window int64) int
	// AtLimit is the limit the agent's last turn ended on, nil when it did not.
	AtLimit(q db.Q, agent string) *Limit
	// Settle closes the agent's cold-start measurement once its first turn has ended.
	Settle(q db.Q, agent string)
}

// Delivery is the delivery layer as supervise calls it.
type Delivery interface {
	NoteFailure(agent, why string) // why "" clears
	TrackBackgroundWork(q db.Q, agent string, row *db.AgentState)
	DeliverQueued(q db.Q, agent string) bool
	NudgeForgottenResolve(q db.Q, agent string, row *db.AgentState, now int64)
	// SessionPresent is whether there is a session to type into, not only the shell it left behind.
	SessionPresent(agent string) bool
	HasBackgroundWork(q db.Q, agent string) bool
	// SubagentWait is why the agent takes no new work: past its turn, its own subagents still run; "" when they do not.
	SubagentWait(agent string, now int64) string
}

// Messaging is the retry of sends and landings: what could not be sent at once is tried again every tick.
type Messaging interface {
	LandingSweep(q db.Q, agent string)
	TellUndelivered(q db.Q, agent string)
}

// WakePending is WakeAgent's reason when the wake has not ended: it is still going on, and a later call tells how it ended.
const WakePending = "the wake is still going on"

// Lifecycle is the session lifecycle as the tick calls it.
type Lifecycle interface {
	WaitingFor(q db.Q, agent string) bool
	ResumableWithoutTerminal(row *db.AgentState) bool
	WakeAgent(q db.Q, agent string) (bool, string)
	StartOrWakeNeeded(q db.Q, agent string, row *db.AgentState) *Need
	WorkRank(q db.Q, agent string, row *db.AgentState) (workrank.WorkRank, error)
	StartForWork(q db.Q, agent string) string
	// ColdBeforeSend is nil when it did not apply, true when it closed the session, false when it applied and closed nothing.
	ColdBeforeSend(q db.Q, agent string, row *db.AgentState, now int64, st Status) *bool
	ShouldClose(q db.Q, agent, state string, row *db.AgentState, now int64, st Status) bool
	CloseAgent(q db.Q, agent string, st Status) (bool, string)
	RestartAgent(q db.Q, agent string, st Status, by string, applying []string, cause string, fresh bool) (bool, string)
	TriggersApply(row *db.AgentState) bool
	// Relocates is whether the agent's open session runs on a machine its task may not start on.
	Relocates(agent string) bool
	// CannotStart is why the agent's machine can start no session of its now, whatever its load; none when it can.
	CannotStart(agent string) hold.Reason
	// RestartNow is the fresh RestartAgent of a switch a person told to go now: it does not wait for the turn or for subagents.
	RestartNow(q db.Q, agent string, st Status, by string, applying []string, cause string) (bool, string)
	// ModelRefusal is why no account here can run the agent's configured model, "" when one can or the model is not what stops it.
	ModelRefusal(agent string) string
}

// Handoff is the handoff, the move between accounts and the handoff note.
type Handoff interface {
	SettleOwedClear(q db.Q, agent string) bool
	// SettleEnding records the close of a session that outlived its terminal once it has ended.
	SettleEnding(q db.Q, agent string)
	// RunPendingMove runs a person's move the agent keeps once its turn (or move_now's note) is over; whether it acted.
	RunPendingMove(q db.Q, agent string) bool
	// Movable is whether the trigger kind may be answered by a move to another account.
	Movable(kind string) bool
	// MovePlan is where an agent at the wall moves: the account to move to ("" for none) and why not.
	MovePlan(q db.Q, agent, kind string) (dest, why string)
	// MoveToRoom moves a walled agent to an account with room; whether it moved.
	MoveToRoom(q db.Q, agent string, t Trigger) bool
	// PerformHandoff runs the handoff for the trigger; dest "" lets it choose where to. False when it degraded or failed.
	PerformHandoff(q db.Q, agent string, t Trigger, dest string) bool
	// CompactWaits is whether the context compact the reading fired waits for the agent's task in progress to close.
	CompactWaits(q db.Q, agent string) bool
	// NoteHold is whether a close should wait for the agent's handoff note; NoteAtCacheEdge asks for the note while an idle session's
	// prompt cache nears its end.
	NoteHold(q db.Q, agent string, now int64) bool
	NoteAtCacheEdge(q db.Q, agent string, now int64, st Status)
}

// Reconciler is the lifecycle's reconciler as the tick calls it.
type Reconciler interface {
	Sweep(q db.Q, actions *[]string)
	ExpireHandoffs(q db.Q) []string
	// StallAgent counts a failure against the agent: a real failure in one agent's turn stalls it, a resource shortage does not.
	StallAgent(q db.Q, agent string, actions *[]string, err error, kind string)
}

// Sweeps are the passes the tick makes before the per-agent turns and the ones it hands to the daemon's other packages.
type Sweeps struct {
	BlockedSweep    func(q db.Q, now int64)
	SettleWakes     func(q db.Q) error
	CollectSnapshot func(q db.Q) error
	PollUsage       func(q db.Q) error // starts a read and returns: it does not wait on one
	RelinkAccounts  func() (map[string][]string, error)
}

// Observe is what the tick's last pass records and learns from: the usage samples, the token log, the dollar pace and the account factors.
type Observe interface {
	ReadAccount(acct string) Status
	RecordUsageSample(q db.Q, acct string, st Status) error
	PruneUsageSamples(q db.Q) error
	IngestTokens(q db.Q, acct string) error
	PruneTokens(q db.Q) error
	RefreshDollarPace(q db.Q) error
	// RefreshFactors recomputes each account's dollars per point of its windows (usage.RefreshFactors).
	RefreshFactors(q db.Q) error
}
