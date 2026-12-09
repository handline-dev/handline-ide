package usage

// The verdicts of a usage window at the pace so far (WindowOutlook).
const (
	OutlookOK    = "ok"    // it lasts until its reset
	OutlookShort = "short" // at the pace so far it runs out before its reset
	OutlookOut   = "out"   // nothing is left now
)

// WindowOutlook is whether a window used usedPct of, spanS long and resetting at reset (unix seconds, 0 unknown), lasts until its
// reset at the pace so far, now being unix seconds. Too little of the window gone to make a pace (less than OutlookMinSpanS, or a
// fifth of a shorter window), no known reset or a reset passed says ok: no guess.
func WindowOutlook(usedPct float64, spanS, reset, now int64) string {
	if reset != 0 && reset <= now {
		return OutlookOK // a reading from before its reset: the window is new
	}
	if usedPct >= 100 {
		return OutlookOut
	}
	if !paceKnown(spanS, reset, now) {
		return OutlookOK
	}
	if usedPct*float64(spanS) > 100*float64(gone(spanS, reset, now)) {
		return OutlookShort
	}
	return OutlookOK
}

// gone is how much of the window has passed, in seconds.
func gone(spanS, reset, now int64) int64 { return spanS - (reset - now) }

// paceKnown is whether enough of the window has gone to make a pace of it.
func paceKnown(spanS, reset, now int64) bool {
	return spanS > 0 && reset > now && gone(spanS, reset, now) >= min(int64(OutlookMinSpanS), spanS/5)
}

// WeekShort is whether the accounts' weeks together, each weighed by its plan budget, run out before their resets at the pace so far:
// the budget each would spend by its reset at its pace adds up to more than the budgets. Accounts with no reading, no budget or too
// little of their week gone count as on pace. weeks gives each account's week reset (unix seconds), by account.
func WeekShort(bs []AccountBudget, resets map[string]int64, now int64) bool {
	var budget, projected float64
	for _, b := range bs {
		if b.UsedPct == nil || b.WeekUSD <= 0 {
			continue
		}
		budget += b.WeekUSD
		reset := resets[b.Account]
		if !paceKnown(WeekS, reset, now) {
			projected += b.WeekUSD * min(*b.UsedPct, 100) / 100
			continue
		}
		projected += b.WeekUSD * *b.UsedPct / 100 * float64(WeekS) / float64(gone(WeekS, reset, now))
	}
	return budget > 0 && projected > budget
}
