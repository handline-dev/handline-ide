package usage

import (
	"encoding/json"
	"maps"
	"strconv"
)

// WeekLog is what the samples given to Add tell of the accounts' weeks: each one's last reading, and when it rose. The zero value is ready.
type WeekLog struct {
	first map[string]int64 // each account's first valid weekly sample
	last  map[string]windowPoint
	rises []weekRise // of the last PoolPaceS, as they came
}

// weekRise is the points an account's week rose by, at the sample that shows it.
type weekRise struct {
	ts      int64
	account string
	points  float64
}

// Add reads one sample: its account's windows (usage_samples.windows) as they were at ts. An account's samples come in time order.
func (l *WeekLog) Add(account string, ts int64, windows string, loggedOut bool) {
	_, week, _, ok := windowsOf(sampleRow{"ts": json.Number(strconv.FormatInt(ts, 10)), "windows": windows, "logged_out": loggedOut})
	prev, seen := l.last[account]
	if !ok || seen && week.TS < prev.TS {
		return
	}
	if l.last == nil {
		l.first, l.last = map[string]int64{}, map[string]windowPoint{}
	}
	l.last[account] = week
	if !seen {
		l.first[account] = ts
		return
	}
	up := week.Used // a new week's
	if week.Used >= prev.Used || prev.Used-week.Used < earlyFallPct && week.Reset == prev.Reset {
		up = max(0, week.Used-prev.Used) // a small fall within a week is a correction of the reading
	}
	if up > 0 {
		l.rises = append(l.rises, weekRise{ts, account, up})
	}
	for len(l.rises) > 0 && l.rises[0].ts <= ts-PoolPaceS {
		l.rises = l.rises[1:]
	}
}

// WeekUse is a WeekLog as it stood at a time: each account's first sample time, last reading and points used over the last PoolPaceS.
type WeekUse struct {
	first  map[string]int64
	last   map[string]windowPoint
	points map[string]float64
}

// At is the log at now, including only rises within the last PoolPaceS.
func (l *WeekLog) At(now int64) WeekUse {
	u := WeekUse{first: maps.Clone(l.first), last: maps.Clone(l.last), points: map[string]float64{}}
	for _, r := range l.rises {
		if r.ts > now-PoolPaceS {
			u.points[r.account] += r.points
		}
	}
	return u
}
