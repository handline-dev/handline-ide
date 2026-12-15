package usage

import "math"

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
	bucket := func(used *int, reset int64, length float64) {
		if used == nil || reset == 0 || length <= 0 {
			return
		}
		elapsed := 1 - math.Min(1, math.Max(0, float64(reset-now)/length))
		most, ok = math.Min(most, elapsed+PaceBurst-float64(*used)/100), true
	}
	bucket(st.ShortTrusted(), st.Short.Reset, float64(st.Short.Minutes*60))
	bucket(st.LongTrusted(), st.Long.Reset, WeekS)
	if !ok {
		return 0, false
	}
	return most, true
}

// The pace line: it ends at PaceTarget percent of the week, and up to PaceAheadPts points ahead of it is still on it.
const (
	PaceTarget   = 98
	PaceAheadPts = 10
	// SplitKey is how agents are spread over accounts: SplitAuto, the default, places and moves them; SplitManual never does, and an
	// agent stays on the account it is on and waits at its wall (a person's move still goes).
	SplitKey    = "account_split"
	SplitAuto   = "auto"
	SplitManual = "manual"
)

// PolicyKey is the cluster's usage policy, whether extra hands (a subagent, a seat) start while an account is over its pace: PolicyPace,
// the default, starts them only while there is room on pace; PolicyFast starts them until an account's limit. Neither holds an agent's
// own work or decides which account anything runs on.
const (
	PolicyKey  = "usage_policy"
	PolicyPace = "pace"
	PolicyFast = "fast"
)

// PolicyOf is usage_policy as config says it, PolicyPace when unset or unknown.
func PolicyOf(cfg Config) string {
	if cfg[PolicyKey] == PolicyFast {
		return PolicyFast
	}
	return PolicyPace
}

// ManualSplit is whether config says account_split manual.
func ManualSplit(cfg Config) bool { return cfg[SplitKey] == SplitManual }

// SplitOf is account_split as config says it, SplitAuto when unset or unknown.
func SplitOf(cfg Config) string {
	if ManualSplit(cfg) {
		return SplitManual
	}
	return SplitAuto
}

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
// or no reset. The week runs from its reset less 7 days to its end: the reset, or the subscription end when that comes first. The line
// is PaceTarget times the share of that week passed.
func PaceOf(st *AccountStatus, now float64) *Pace {
	used := st.Long.Pct
	if used == nil || st.Long.Reset == 0 || float64(st.Long.Reset) <= now {
		return nil
	}
	start := float64(st.Long.Reset - WeekS)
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
	case ahead <= PaceAheadPts:
		p.State = PaceAhead
	default:
		p.State = PaceOver
	}
	return p
}

// PaceNow is the account's pace now.
func (e *Env) PaceNow(acct string) *Pace { return PaceOf(e.Read(acct), e.now()) }

// OverPace is why no extra hands start on any of accts under the usage policy: each is over its pace for the week. "" when the policy
// is fast, or one of them is behind, ahead or of unknown pace, or there are none.
func (e *Env) OverPace(accts []string) string {
	if len(accts) == 0 || PolicyOf(e.config()) == PolicyFast {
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
