package usage

// The verdicts of a usage window at the pace so far (WindowOutlook).
const (
	OutlookOK    = "ok"    // it lasts until its reset
	OutlookShort = "short" // at the pace so far it runs out before its reset
	OutlookOut   = "out"   // nothing is left now
)

// WindowOutlook is whether a window used usedPct of lasts until its
// reset at the pace so far, now being unix seconds. Too little of the window gone to make a pace (paceWait), no known reset or a reset
// passed says ok: no guess.
func WindowOutlook(usedPct float64, w Span, now int64) string {
	if w.Reset != 0 && w.Reset <= now {
		return OutlookOK // a reading from before its reset: the window is new
	}
	if usedPct >= 100 {
		return OutlookOut
	}
	if !paceKnown(w, now) {
		return OutlookOK
	}
	if usedPct*float64(w.Reset-w.From) > 100*float64(now-w.From) {
		return OutlookShort
	}
	return OutlookOK
}

// paceKnown is whether enough of the window has gone to make a pace of it.
func paceKnown(w Span, now int64) bool {
	return w.Reset > now && w.Reset > w.From && now-w.From >= paceWait(w.Reset-w.From)
}

// paceWait is how much of a window of length seconds has to go before its pace says anything of the rest: a fifth of it, at most a day.
// A week's first hours are often a burst that stretched over the week would run it out several times.
func paceWait(length int64) int64 {
	return min(86400, length/5)
}

// WeekShort is whether the accounts' weeks together, each weighed by its plan budget, run out before their resets at the pace so far:
// the budget each would spend by its reset at its pace adds up to more than the budgets. Accounts with no reading, no budget or too
// little of their week gone count as on pace. weeks gives each account's week.
func WeekShort(bs []AccountBudget, weeks map[string]Span, now int64) bool {
	var budget, projected float64
	for _, b := range bs {
		if b.UsedPct == nil || b.WeekUSD <= 0 {
			continue
		}
		budget += b.WeekUSD
		w := weeks[b.Account]
		if !paceKnown(w, now) {
			projected += b.WeekUSD * min(*b.UsedPct, 100) / 100
			continue
		}
		projected += b.WeekUSD * *b.UsedPct / 100 * float64(w.Reset-w.From) / float64(now-w.From)
	}
	return budget > 0 && projected > budget
}
