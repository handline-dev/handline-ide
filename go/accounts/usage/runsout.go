package usage

// The verdicts of a usage window as it is guessed to go (WindowOutlook, WeekOutlook).
const (
	OutlookOK    = "ok"    // it lasts until its reset
	OutlookShort = "short" // it runs out before its reset
	OutlookOut   = "out"   // nothing is left now
)

// Span is when a window began and when it resets; Reset 0 is not known.
type Span struct{ From, Reset int64 }

// SpanOf is the span of a window lengthS long that resets at reset.
func SpanOf(reset, lengthS int64) Span { return Span{From: reset - lengthS, Reset: reset} }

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
func paceWait(length int64) int64 {
	return min(86400, length/5)
}

// WeekOutlook is WindowOutlook for a week: short is the accounts' guess running it out before its reset (PoolWeek.RunsOut).
func (w PoolWeek) WeekOutlook(usedPct float64, reset, now int64) string {
	switch {
	case reset != 0 && reset <= now:
		return OutlookOK
	case usedPct >= 100:
		return OutlookOut
	case w.RunsOut != nil:
		return OutlookShort
	}
	return OutlookOK
}
