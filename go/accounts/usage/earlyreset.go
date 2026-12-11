package usage

import (
	"encoding/json"
	"maps"
	"strconv"
)

// A vendor can reset a week early and keep its reset time. The samples show it: what is used falls back before that reset. The week
// then began when it fell, not a whole week before its reset.

// earlyFallPct is how many points a week's use must fall by to be an early reset; less is a correction of the reading.
const earlyFallPct = 5

// EarlyReset is a window's reset at At, before the one it was due at Reset (to the minute). The zero value is none.
type EarlyReset struct{ At, Reset int64 }

// resetEarly is the early reset p shows after prev, one window's readings in time order. One in the last hour before the reset that was
// due is that reset.
func resetEarly(prev, p windowPoint) (EarlyReset, bool) {
	if prev.Used-p.Used < earlyFallPct || prev.Reset-p.TS <= OutlookMinSpanS || p.Reset < prev.Reset {
		return EarlyReset{}, false
	}
	return EarlyReset{At: p.TS, Reset: prev.Reset}, true
}

// Span is when a window began and when it resets; Reset 0 is not known.
type Span struct{ From, Reset int64 }

// SpanOf is the span of a window lengthS long that resets at reset, early being its latest early reset: it began at that one when the
// reset time was kept, else lengthS before its reset.
func SpanOf(reset, lengthS int64, early EarlyReset) Span {
	s := Span{From: reset - lengthS, Reset: reset}
	if early.Reset == toMinute(reset) {
		s.From = max(s.From, early.At)
	}
	return s
}

// toMinute is a reset to the minute: the same one comes back a second apart.
func toMinute(reset int64) int64 { return (reset + 30) / 60 * 60 }

// EarlyResets is each account's latest early reset of its week, by account, from the samples given to Add. The zero value is ready.
type EarlyResets struct {
	last  map[string]windowPoint
	early map[string]EarlyReset
}

// Add reads one sample: its account's windows (usage_samples.windows) as they were at ts. Samples come in time order.
func (c *EarlyResets) Add(account string, ts int64, windows string, loggedOut bool) {
	_, week, _, ok := windowsOf(sampleRow{"ts": json.Number(strconv.FormatInt(ts, 10)), "windows": windows, "logged_out": loggedOut})
	prev, seen := c.last[account]
	if !ok || seen && week.TS < prev.TS {
		return
	}
	if c.last == nil {
		c.last, c.early = map[string]windowPoint{}, map[string]EarlyReset{}
	}
	if r, early := resetEarly(prev, week); early {
		c.early[account] = r
	}
	c.last[account] = week
}

// Latest is each account's latest early reset; one with none is absent.
func (c *EarlyResets) Latest() map[string]EarlyReset { return maps.Clone(c.early) }
