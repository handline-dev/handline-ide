package usage

// A vendor can reset a week early and keep its reset time. The samples show it: what is used falls back before that reset.

// earlyFallPct is how many points a week's use must fall by to be an early reset; less is a correction of the reading.
const earlyFallPct = 5

// resetEarly is whether p shows an early reset since prev, one window's readings in time order. One in the last hour before the reset
// that was due is that reset.
func resetEarly(prev, p windowPoint) bool {
	return prev.Used-p.Used >= earlyFallPct && prev.Reset-p.TS > OutlookMinSpanS && p.Reset >= prev.Reset
}

// toMinute is a reset to the minute: the same one comes back a second apart.
func toMinute(reset int64) int64 { return (reset + 30) / 60 * 60 }
