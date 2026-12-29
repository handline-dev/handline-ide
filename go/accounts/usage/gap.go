package usage

import (
	"cmp"
	"fmt"
	"math"

	"github.com/handline/handline/go/data/states"
)

// The ranking of the accounts a start fits on, in points of the week, so the plan's size does not decide it: a plan's fee per point of
// usage is the same for a small and a large plan, so a point left to lapse costs the same wherever it is. The account whose week needs
// the most points per hour to be used by its end, less what its agents use now, takes the next start; once no week needs more, the
// start goes where it lasts longest before a move line.

// RepickGain is how many points per hour more another account's gap must be for a closed agent to wake there instead of at home: about
// a typical agent's use of a Pro week in an hour, and well above what one point of rounding in a week moves its gap. It is in
// points, the unit of the gap, so the wake path needs no dollar factor.
const RepickGain = 1.0

// Standing is where an account stands for one more agent.
type Standing struct {
	// Gap is the points of the week per hour the account must still take to use it by its end (WeekEndsIn), less what the agents
	// working on it use now.
	Gap float64
	// Known is whether Gap could be read: a fresh week reading, a week not yet over, and a week factor.
	Known bool
	// RunwayS is how long one more agent lasts there, with its start, before the first line agents move off at: the 5-hour window's or
	// the week's. +Inf when neither can be told.
	RunwayS float64
	// Starved is whether the account's week would lapse with no agent on it: its gap is known and positive and no agent holds it (Load.Holding).
	// Where it matters the account also fits the start (Env.Standing, Pick's fit list).
	Starved bool
}

// weekGap is Standing.Gap of the account ld is the load of.
func weekGap(st *AccountStatus, ld *Load) (float64, bool) {
	used := st.LongTrusted()
	if used == nil || st.LongSource() == "carried_old" || ld == nil || ld.Costs == nil {
		return 0, false
	}
	f := ld.Costs.factors[ld.Account].Long.USDPerPct
	if f <= 0 {
		return 0, false
	}
	left, ok := WeekEndsIn(st, st.NowS())
	if !ok || left <= 0 {
		return 0, false
	}
	return float64(max(0, LongBlock-*used))/(left/3600) - ld.USDPerH/f, true
}

// weekLastsS is how long the week takes to reach its WeekLine with the agents working there and agent, with what the starts its
// reading cannot show cost it; ok false where the week or its factor is unknown.
func weekLastsS(st *AccountStatus, ld *Load, agent string) (float64, bool) {
	week := st.LongTrusted()
	if week == nil || ld == nil || ld.Costs == nil {
		return 0, false
	}
	f := ld.Costs.factors[ld.Account]
	if f.Long.USDPerPct <= 0 {
		return 0, false
	}
	usd, _, _ := ld.Costs.USDPerMin(agent)
	rate := (ld.USDPerH/60 + usd) / 60 / f.Long.USDPerPct
	startUSD := ld.Starts * max(0, f.Short.USDPerPct)
	if tokens := ld.Costs.StartTokens(agent); tokens > 0 {
		startUSD += ld.Costs.startUSD(agent, tokens)
	}
	resetIn := 0.0
	if st.Long.Reset != 0 {
		resetIn = float64(st.Long.Reset) - st.NowS()
	}
	return LastsS(float64(*week)+startUSD/f.Long.USDPerPct, float64(states.WeekLine(st.WeekLine)), rate, resetIn), true
}

// standingOf is the account's Standing for agent; shortLasts is how long its 5-hour window lasts to its line with agent (ShortFit), nil
// unknown.
func standingOf(st *AccountStatus, ld *Load, shortLasts *float64, agent string) Standing {
	s := Standing{RunwayS: posInf}
	s.Gap, s.Known = weekGap(st, ld)
	s.Starved = s.Known && s.Gap > 0 && ld != nil && ld.Holding == 0
	if shortLasts != nil {
		s.RunwayS = *shortLasts
	}
	if w, ok := weekLastsS(st, ld, agent); ok {
		s.RunwayS = min(s.RunwayS, w)
	}
	return s
}

// compareStanding orders two accounts for a start, the better first: an account starved of agents (one agent is the floor, so its week is
// not left to lapse), then a positive gap; each the larger gap first; then the longer runway; an account whose gap cannot be read after
// every one whose can. byGap false (no account fits) leaves the gap and the floor out but for that last rule.
func compareStanding(a, b Standing, byGap bool) int {
	tier := func(s Standing) int {
		switch {
		case !s.Known:
			return 3
		case byGap && s.Starved:
			return 0
		case byGap && s.Gap > 0:
			return 1
		}
		return 2
	}
	if c := cmp.Compare(tier(a), tier(b)); c != 0 {
		return c
	}
	if tier(a) <= 1 {
		return cmp.Compare(b.Gap, a.Gap)
	}
	return cmp.Compare(b.RunwayS, a.RunwayS)
}

// PtPerH is a points-per-hour figure in words: "0.6 pt/h", "-2.0 pt/h".
func PtPerH(v float64) string { return fmt.Sprintf("%.1f pt/h", v) }

// RunwayWords is how long one more agent lasts, "~2h10m", or "unbounded" when it cannot be told.
func (s Standing) RunwayWords() string {
	if math.IsInf(s.RunwayS, 1) {
		return "unbounded"
	}
	return "~" + spanF(s.RunwayS)
}

// Words is the standing as a pick's reason says it.
func (s Standing) Words() string {
	gap := "week gap unknown"
	if s.Known {
		gap = "week gap " + PtPerH(s.Gap)
	}
	return gap + ", runway " + s.RunwayWords()
}

// activeOf is how many agents work on the account ld is the load of, 0 for no load.
func activeOf(ld *Load) int {
	if ld == nil {
		return 0
	}
	return ld.Active
}

// Standing is the account's Standing for agent's start, at load ld.
func (e *Env) Standing(acct, agent string, ld *Load) Standing {
	st := e.ReadAs(acct, agent)
	unfit, lasts := startUnfit(st, ld, startFill(st, activeOf(ld)), agent)
	s := standingOf(st, ld, lasts, agent)
	s.Starved = s.Starved && unfit == ""
	return s
}
