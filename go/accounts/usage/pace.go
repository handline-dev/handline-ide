package usage

import (
	"math"
	"strconv"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/states"
)

// An account's weekly pace: a token bucket on the week, refilled linearly (the week's quota is spent as the week passes) with a 10% burst
// on top. The tokens an account has order the accounts a move picks from; the pace line (PaceOf) is what the pace usage policy reads (OverPace).
const (
	WeekS     = 7 * 86400
	PaceBurst = 0.10 // the share of the week's quota that may be spent ahead of the clock
)

// Headroom is the tokens in the account's tightest bucket, the 5h and the weekly window each judged against its own fill rate: how far
// the window has run, plus the burst, less what is spent, as a share of its quota. Positive is room; zero or less is ahead of the window.
// ok is false when neither figure can be acted on (unread, stale beyond carrying, or rolled over), in which case the pace says nothing.
func Headroom(st *AccountStatus, now int64) (float64, bool) {
	most, ok := math.Inf(1), false
	bucket := func(used *int, w AcctWindow, length int64) {
		if used == nil || w.Reset == 0 || length <= 0 {
			return
		}
		elapsed := 1 - math.Min(1, math.Max(0, float64(w.Reset-now)/float64(w.Reset-windowStart(w, length))))
		most, ok = math.Min(most, elapsed+PaceBurst-float64(*used)/100), true
	}
	bucket(st.ShortTrusted(), st.Short, int64(st.Short.Minutes*60))
	bucket(st.LongTrusted(), st.Long, WeekS)
	if !ok {
		return 0, false
	}
	return most, true
}

// windowStart is when the window w, length seconds long, began: the early reset that kept its reset time, else its reset less length.
func windowStart(w AcctWindow, length int64) int64 {
	if w.Start > 0 && w.Start < w.Reset {
		return w.Start
	}
	return w.Reset - length
}

// The pace line: it ends at PaceTarget percent of the week, and up to the pace_ahead_pts setting's points ahead of it is still on it.
const PaceTarget = 98

// The pace states (Account.pace.state).
const (
	PaceBehind = "behind"
	PaceAhead  = "ahead"
	PaceOver   = "over"
)

// Pace is an account's weekly use against its pace line (Account.pace).
type Pace struct {
	State string
	Line  float64
	Used  int
	RateH float64
}

// PaceOf is the account's pace now, judged on its last weekly reading, which holds until its reset even when stale; nil with no reading
// or no reset. The week runs from its start (windowStart) to its end: the reset, or the subscription end when that comes first. The line
// is PaceTarget times the share of that week passed, and aheadPts is how far ahead of it still counts as ahead.
func PaceOf(st *AccountStatus, now float64, aheadPts int) *Pace {
	used := st.Long.Pct
	if used == nil || st.Long.Reset == 0 || float64(st.Long.Reset) <= now {
		return nil
	}
	start := float64(windowStart(st.Long, WeekS))
	left, _ := WeekEndsIn(st, now)
	end := now + left
	if end <= start {
		return nil
	}
	target := float64(PaceTarget)
	p := &Pace{Used: *used, Line: target * math.Min(1, math.Max(0, (now-start)/(end-start)))}
	if hours := left / 3600; hours > 0 && float64(*used) < target {
		p.RateH = (target - float64(*used)) / hours
	}
	ahead := float64(*used) - p.Line
	switch {
	case ahead <= 0:
		p.State = PaceBehind
	case ahead <= float64(aheadPts):
		p.State = PaceAhead
	default:
		p.State = PaceOver
	}
	return p
}

// PaceNow is the account's pace now.
func (e *Env) PaceNow(acct string) *Pace {
	ahead, err := strconv.Atoi(config.PaceAheadPts.In(e.config()))
	if err != nil {
		ahead, _ = strconv.Atoi(config.DefaultPaceAheadPts)
	}
	return PaceOf(e.Read(acct), e.now(), ahead)
}

// WeekLineOf is the percent of an account's week at which agents move off it under the usage policy: fast runs the week to its limit
// (states.WeekWallPct), pace keeps the last of it (states.MoveBeforeWeekPct).
func WeekLineOf(cfg Config) int {
	if config.UsagePolicy.In(cfg) == config.PolicyFast {
		return states.WeekWallPct
	}
	return states.MoveBeforeWeekPct
}

// OverPace is why no extra hands start on any of accts under the usage policy: each is over its pace for the week. "" when the policy
// is fast, or one of them is behind, ahead or of unknown pace, or there are none.
func (e *Env) OverPace(accts []string) string {
	if len(accts) == 0 || config.UsagePolicy.In(e.config()) == config.PolicyFast {
		return ""
	}
	for _, a := range accts {
		if p := e.PaceNow(a); p == nil || p.State != PaceOver {
			return ""
		}
	}
	if len(accts) == 1 {
		return OverPaceOne
	}
	return OverPaceAll
}

// OverPaceOne and OverPaceAll are OverPace's reasons, for one account and for several.
const (
	OverPaceOne = "its account is over its pace for the week"
	OverPaceAll = "every account it may run on is over its pace for the week"
)

// IsOverPace is whether why, a reason no session can start, is OverPace's.
func IsOverPace(why string) bool { return why == OverPaceOne || why == OverPaceAll }

// Headroom is the account's headroom now, for ordering accounts by pace: the larger, the slower-paced.
func (e *Env) Headroom(acct string) (float64, bool) { return Headroom(e.Read(acct), int64(e.now())) }
