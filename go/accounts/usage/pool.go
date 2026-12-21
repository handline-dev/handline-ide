package usage

import (
	"cmp"
	"slices"
	"sort"
)

// The guess of the accounts' weeks, made of all of them together: agents move between accounts, so one account's own use says only who
// sat there. They go on at what all of them used over the last days, the account whose week resets first spent first.

const (
	// PoolPaceS: the pace is what the accounts used together over this long.
	PoolPaceS = 3 * 86400
	// poolPaceMinS: samples that go back less than this count as this long, so a first burst is not stretched over the days ahead.
	poolPaceMinS = 86400
)

// Pool is the guess for the accounts together, from now to GuessS past it.
type Pool struct {
	// PerDay is what they use together a day, in the weights' unit: plan money, or whole weeks when no account has a budget.
	PerDay float64
	// RunsOut is when no account has anything left: now when none has, nil when one always does.
	RunsOut *int64
	// Weeks are each account's part. One not read for a week, or that ended, has none.
	Weeks map[string]PoolWeek
}

// PoolWeek is an account's week as Pool spends it. One with no budget beside accounts with one is not spent: it keeps its reading.
type PoolWeek struct {
	// Forecast is what it leaves at its next reset, nil when there is none to make: a reading older than OutlookMaxAgeS, no reset known, no
	// budget beside accounts with one, or an account out or ending before it.
	Forecast *WeekForecast
	// RunsOut is when it has nothing left: now when it has none, nil when it lasts to its reset or the account ends or is out before.
	RunsOut *int64
	guess   []TracePoint // its corners, a reset two points at one time
}

// left is the percent left at t, after a reset at t; nil with no guess.
func (w PoolWeek) left(t int64) *float64 {
	i := sort.Search(len(w.guess), func(i int) bool { return w.guess[i].At > t })
	if i == 0 {
		return nil
	}
	p := w.guess[i-1]
	if i == len(w.guess) || p.At == t {
		return p.Left
	}
	q := w.guess[i]
	return leftOf(*p.Left + (*q.Left-*p.Left)*float64(t-p.At)/float64(q.At-p.At))
}

// Guess is the week left of the accounts together, weighed by w, just past now, every GuessStepS from it up to GuessS, and where a straight line
// between those points would miss a corner: at an account's run-out, and a second before and at its reset or end.
func (p Pool) Guess(now int64, w WeekWeights) []OutlookPoint {
	times := append(grid(now+1, now, now+GuessS, GuessStepS, GuessStepS), now+1)
	names := make([]string, 0, len(p.Weeks))
	for a, week := range p.Weeks {
		names = append(names, a)
		for i, c := range week.guess {
			if c.At <= now || c.At > now+GuessS {
				continue
			}
			times = append(times, c.At)
			if i > 0 && week.guess[i-1].At == c.At && c.At-1 > now {
				times = append(times, c.At-1)
			}
		}
	}
	slices.Sort(names)
	slices.Sort(times)
	var out []OutlookPoint
	left := make([]*float64, len(names))
	for _, t := range slices.Compact(times) {
		for i, a := range names {
			left[i] = p.Weeks[a].left(t)
		}
		if mean, ok := w.MeanOf(names, left); ok {
			out = append(out, OutlookPoint{At: t, Left: &mean})
		}
	}
	return out
}

// poolAccount is an account while PoolOf spends it.
type poolAccount struct {
	name       string
	weight     float64
	left       float64 // percent
	reset, end int64   // end 0: it does not end
	gone       bool    // logged out or ended
	renewed    bool    // it reset since now
	forecasts  bool
	week       PoolWeek
}

func (a *poolAccount) mark(t int64) {
	a.week.guess = append(a.week.guess, TracePoint{At: t, Left: leftOf(a.left)})
}

// PoolOf is the guess for accounts from what their weeks used (u). ends is when an account that ends stops, outSince names the ones that
// cannot be used now beside those whose last reading says so, w weighs them.
func PoolOf(u WeekUse, accounts []string, now int64, ends, outSince map[string]float64, w WeekWeights) Pool {
	pool := Pool{Weeks: map[string]PoolWeek{}}
	var as []*poolAccount
	until := now + GuessS
	span := int64(poolPaceMinS)
	var spent float64
	for _, name := range accounts {
		weight := w.of(name)
		spent += u.points[name] / 100 * weight
		if first, read := u.first[name]; read && weight > 0 {
			span = max(span, min(PoolPaceS, now-first))
		}
		if a := poolAccountOf(u, name, now, ends, outSince, w); a != nil {
			as = append(as, a)
			until = max(until, a.reset)
		}
	}
	pool.PerDay = spent * 86400 / float64(span)
	slices.SortStableFunc(as, func(a, b *poolAccount) int { return cmp.Compare(a.name, b.name) })
	pool.spend(as, now, until)
	for _, a := range as {
		pool.Weeks[a.name] = a.week
	}
	return pool
}

// poolAccountOf is name as it stands at now; nil when it has ended or was not read for a week.
func poolAccountOf(u WeekUse, name string, now int64, ends, outSince map[string]float64, w WeekWeights) *poolAccount {
	last, read := u.last[name]
	end, ended := ends[name]
	if !read || now-last.TS > WeekS || ended && float64(now) >= end {
		return nil
	}
	a := &poolAccount{name: name, weight: w.of(name), left: 100 - min(100, last.Used), reset: last.Reset}
	if ended {
		a.end = int64(end)
	}
	if a.reset == 0 {
		a.reset = now + WeekS // no week open: the next one opens with the next use
	}
	for ; a.reset <= now; a.reset += WeekS { // it reset since the last reading
		a.left = 100
	}
	a.forecasts = last.Reset != 0 && a.weight > 0 && now-last.TS <= OutlookMaxAgeS
	if _, out := outSince[name]; out || last.Out {
		a.left, a.gone = 0, true
	} else if a.left == 0 {
		a.week.RunsOut = &now
	}
	a.mark(now)
	return a
}

// spend goes from now to until at the pool's pace, from one reset, end or account run out to the next.
func (p *Pool) spend(as []*poolAccount, now, until int64) {
	for t := now; t < until; {
		next := until
		var from *poolAccount // the one spent now
		budgeted := false
		for _, a := range as {
			budgeted = budgeted || a.weight > 0
			next = min(next, a.reset)
			if a.end > t {
				next = min(next, a.end)
			}
			if a.weight > 0 && a.left > 0 && (from == nil || a.reset < from.reset) {
				from = a
			}
		}
		if from == nil && budgeted && p.RunsOut == nil && t <= now+GuessS {
			p.RunsOut = atTime(t)
		}
		if from != nil && p.PerDay > 0 {
			pace := p.PerDay / 86400 / from.weight * 100
			if lasts := from.left / pace; lasts <= float64(next-t) {
				next, from.left = t+max(1, int64(lasts)), 0
				if !from.renewed {
					from.week.RunsOut = atTime(next)
				}
			} else {
				from.left -= pace * float64(next-t)
			}
		}
		for _, a := range as {
			a.pass(next)
		}
		t = next
	}
}

func atTime(t int64) *int64 { return &t }

// pass marks the account at t and what happens to it then: its end, or its week's reset.
func (a *poolAccount) pass(t int64) {
	a.mark(t)
	if a.end == t {
		a.left, a.gone = 0, true
		a.mark(t)
	}
	if a.reset != t {
		return
	}
	a.reset += WeekS
	if a.gone {
		return
	}
	if a.forecasts && !a.renewed {
		a.week.Forecast = &WeekForecast{At: t, Unused: a.left}
	}
	a.left, a.renewed = 100, true
	a.mark(t)
}
