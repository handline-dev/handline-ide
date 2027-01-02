// Package states is the states an agent is in, what wakes each, and the timing constants the daemon runs on.
package states

import (
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
	"github.com/handline/handline/go/data/sessionstate"
)

const (
	Idle     = rowstate.Idle
	Queued   = rowstate.Queued
	Running  = rowstate.Running
	Handoff  = rowstate.Handoff
	Degraded = rowstate.Degraded
	Parked   = rowstate.Parked
	Stalled  = rowstate.Stalled
)

// Evaluated is what the tick looks at (8.4). Anything but STALLED has a way back.
var Evaluated = map[string]bool{Running: true, Handoff: true, Parked: true, Queued: true, Idle: true, Degraded: true}

// Waker says what wakes each state the daemon can write; a state without a way back would sit idle for ever.
var Waker = map[string]string{
	Running:  "the agent's own Stop hook ends its turn - the daemon never touches a RUNNING row",
	Idle:     "would_wake, the moment a request or an answer is waiting for it",
	Queued:   "would_wake dispatches it at once - it already has work",
	Handoff:  "the handoff's own step commits, or expire_handoffs() times it out into DEGRADED",
	Degraded: "the daemon retries it itself after DegradedRetryS",
	Parked:   "wake_at - the usage window, the async-reply fallback, or the short move recheck",
	Stalled:  "a person: w, behind a confirmation (unstall, folded into wake)",
}

const (
	// MovingMark is the word a moving row's detail and view show; ParkReason, not the word, says a row is moving.
	MovingMark = "moving"
	// ByHandMark is the trigger kind of a park a person started by hand.
	ByHandMark = "by hand"
	// EarlyUsageTrigger is a handoff short of the wall, at MoveBeforePct: a move to an account with room, never a wait for a reset.
	EarlyUsageTrigger = "usage_early"
	// MoveOwedKind is the event that makes a closed agent's next wake start on the account it names.
	MoveOwedKind = "move_owed"
	// MoveBeforePct is the percent of its account's 5-hour window at which an idle agent with work waiting moves to an account with room
	// before it reaches the wall, and past which a new start goes elsewhere when another account fits; MoveBeforeWeekPct is its week's
	// under the pace usage policy (WeekLine).
	MoveBeforePct     = 90
	MoveBeforeWeekPct = 98
	// WeekWallPct is the week's line under the fast usage policy: the week is run to its limit, since what is left of it at its reset
	// is lost, and a turn that meets the wall moves on as at any wall.
	WeekWallPct = 100
	// CompactAskedKind is the event session.compact writes: the tick hands the agent off until a handoff or a new session comes after it.
	// It is also that handoff's kind and the cause of the session after it: handled as a full context, but not called one.
	CompactAskedKind = "compact_asked"
	// FreshTaskKind marks a fresh session after a finished task.
	FreshTaskKind = "task_done"
	// ResumeMaxContext is the most context a cold resume is worth, measured over the next 10 to 60 calls in token cost: a resume past
	// an hour of idle reads its whole context again at about 3 to 4 times the price of a fresh start's reading of the handoff, and the two cost
	// the same at about 50k; with the note's own turn it is about 55k, rounded to 60k.
	ResumeMaxContext = 60_000
	// CarryMaxContext is the most context worth carrying into an unrelated next task with no gap: the session that goes on costs the
	// same as a fresh start at about 80k over a task's median 40 calls (116k over 10, 67k over 60).
	CarryMaxContext = 80_000
)

// WeekLine is line, the percent of its week at which an account is left for another, or MoveBeforeWeekPct when none was given.
func WeekLine(line int) int {
	if line == 0 {
		return MoveBeforeWeekPct
	}
	return line
}

// ParkReason is why the daemon parked or queued row, from the column its writer set.
func ParkReason(row *db.AgentState) verdict.ParkReason {
	return verdict.ParseParkReason(row.ParkReason.String)
}

// The timing constants, in seconds.
const (
	LimitSettleS           = 30
	DegradedRetryS         = 600
	AssumedAccountRecheckS = 300
	LoginCheckCooldownS    = 300
	UsagePollS             = 120
	UsageMaxAgeS           = 900
	UsageFailBackoffCapS   = 1800
	// IdleCloseS is how long an idle agent's session stays open: long enough for a quick follow-up, short enough to give its memory back.
	IdleCloseS = 600
	// BgGraceS is the one background clock: an agent whose background work holds something (its idle close, its prompt cache's lead, a
	// context clear) is told once, and the work ends this long after: time for a turn that stops it or writes down what it was.
	BgGraceS int64 = 300
	// NoticeDigestS: notices to an agent are held this long after the first, then typed once as a digest at its prompt, so a burst costs
	// it one turn (supervisor.SweepDigests).
	NoticeDigestS       = 300
	PromptCacheS        = 3600
	ResumeWarmS         = PromptCacheS - 300
	HandoffDeadlineS    = sessionstate.HandoffDeadlineS
	MinHandoffIntervalS = 120
)
