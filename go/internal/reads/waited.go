package reads

import (
	"sort"

	"github.com/handline/handline/go/data/db"
)

// How long work stood waiting on the person, and how their visits went: read from the turn and write events the daemon keeps.

const (
	// visitGapS is the quiet that ends a visit: longer than it with no write of the person's starts the next one. Fixed, not a setting.
	visitGapS = 30 * 60
	// visitLookbackS is how far before the first day the person's writes are read, so a visit going on as it starts is read whole.
	visitLookbackS = 24 * 60 * 60
	// answerSlackS lets a turn the person's write popped land in its visit: the pop's event can be kept a second after the write's.
	answerSlackS = 1
)

// wait is a turn pushed to the person on a task, until the next pop of their turn on it; to is 0 while it is open.
type wait struct{ from, to int64 }

// visit is a run of the person's writes, its first to its last.
type visit struct{ from, to int64 }

// personWaits pairs each turn pushed to person before end with the next pop of their turn on the same task, in the order kept; asked is
// the tasks a turn was pushed to them on. A handoff of theirs while they hold the turn gives the turn on (ReplaceTopTurn) with no pop, so
// it ends the wait too.
func personWaits(q db.Q, person string, end int64) (waits []wait, asked map[int64]bool, err error) {
	rows, err := query(q, "SELECT ts, kind, "+eventTask+" AS task FROM events WHERE kind IN ('task_turn_push', 'task_turn_pop', 'task_handoff') "+
		"AND ts < ? AND json_valid(payload) AND json_extract(payload, CASE kind WHEN 'task_turn_push' THEN '$.to' WHEN 'task_handoff' THEN '$.from' "+
		"ELSE '$.agent' END) = ? "+
		"ORDER BY id", end, person)
	if err != nil {
		return nil, nil, err
	}
	asked = map[int64]bool{}
	open := map[int64][]int{}
	for _, r := range rows {
		task := r.i("task")
		if r.str("kind") == "task_turn_push" {
			asked[task] = true
			open[task] = append(open[task], len(waits))
			waits = append(waits, wait{from: r.i("ts")})
		} else if l := open[task]; len(l) > 0 {
			waits[l[0]].to = r.i("ts")
			open[task] = l[1:]
		}
	}
	return waits, asked, nil
}

// personVisits is the person's visits that reach into [from, end).
func personVisits(q db.Q, person string, from, end int64) ([]visit, error) {
	rows, err := query(q, "SELECT ts FROM events WHERE agent = ? AND kind = 'rpc_write' AND ts >= ? AND ts < ? ORDER BY ts",
		person, from-visitLookbackS, end)
	if err != nil {
		return nil, err
	}
	writes := make([]int64, len(rows))
	for i, r := range rows {
		writes[i] = r.i("ts")
	}
	return visitsOf(writes), nil
}

// visitsOf splits writes, in time order, at each gap longer than visitGapS.
func visitsOf(writes []int64) []visit {
	var out []visit
	for _, t := range writes {
		if n := len(out); n > 0 && t-out[n-1].to <= visitGapS {
			out[n-1].to = t
		} else {
			out = append(out, visit{t, t})
		}
	}
	return out
}

// visitAt is the index of the visit at falls in, -1 between visits.
func visitAt(vs []visit, at int64) int {
	i := sort.Search(len(vs), func(i int) bool { return vs[i].to+answerSlackS >= at })
	if i < len(vs) && vs[i].from <= at {
		return i
	}
	return -1
}

// waitedDay is one day's waits and visits, as NumbersDay has them.
type waitedDay struct {
	ended, inVisit, later []int64 // lengths of the waits ended in the day: all, those pushed in the visit that answered them, the rest
	visitLen, waiting     []int64 // of the visits begun in the day that answered a wait: their lengths, the waits open as each began that had one
	answered              []float64
}

// waitedByDay is, for each day of bounds, the waits ended in it and the visits begun in it that answered one.
func waitedByDay(waits []wait, visits []visit, bounds []int64) []waitedDay {
	out := make([]waitedDay, len(bounds)-1)
	for _, w := range waits {
		d := dayIndex(bounds, w.to)
		if w.to == 0 || d < 0 {
			continue
		}
		n := w.to - w.from
		out[d].ended = append(out[d].ended, n)
		if v := visitAt(visits, w.from); v >= 0 && v == visitAt(visits, w.to) {
			out[d].inVisit = append(out[d].inVisit, n)
		} else {
			out[d].later = append(out[d].later, n)
		}
	}
	for _, v := range visits {
		d := dayIndex(bounds, v.from)
		if d < 0 {
			continue
		}
		answers, waiting, cleared := false, int64(0), 0
		for _, w := range waits {
			in := w.to != 0 && w.to <= v.to+answerSlackS
			answers = answers || (in && w.to >= v.from)
			if w.from < v.from && (w.to == 0 || w.to >= v.from) {
				waiting++
				if in {
					cleared++
				}
			}
		}
		if !answers {
			continue
		}
		out[d].visitLen = append(out[d].visitLen, v.to-v.from)
		if waiting > 0 {
			out[d].waiting = append(out[d].waiting, waiting)
			out[d].answered = append(out[d].answered, float64(cleared)/float64(waiting))
		}
	}
	return out
}

// fields is d as NumbersDay's fields.
func (d waitedDay) fields() map[string]any {
	return map[string]any{
		"wait_median_s":  medianOrNil(d.ended),
		"waits_in_visit": map[string]any{"count": len(d.inVisit), "median_s": medianOrNil(d.inVisit)},
		"waits_later":    map[string]any{"count": len(d.later), "median_s": medianOrNil(d.later)},
		"visits": map[string]any{"count": len(d.visitLen), "median_s": medianOrNil(d.visitLen),
			"waiting_median": medianOrNil(d.waiting), "answered_share": shareMedian(d.answered)},
	}
}

func medianOrNil(xs []int64) any {
	if len(xs) == 0 {
		return nil
	}
	return median(xs)
}

// shareMedian is the lower middle of shares, nil with none.
func shareMedian(xs []float64) any {
	if len(xs) == 0 {
		return nil
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[(len(s)-1)/2]
}

// unaskedShare is, for each day of bounds, the share of the tasks finished in it, not discarded, that are not in asked; nil for a day
// with none.
func unaskedShare(q db.Q, asked map[int64]bool, bounds []int64) ([]any, error) {
	rows, err := query(q, "SELECT id, done_at FROM tasks WHERE done_at >= ? AND done_at < ? AND discarded_at IS NULL", bounds[0], bounds[len(bounds)-1])
	if err != nil {
		return nil, err
	}
	all, unasked := make([]int, len(bounds)-1), make([]int, len(bounds)-1)
	for _, r := range rows {
		if d := dayIndex(bounds, r.i("done_at")); d >= 0 {
			all[d]++
			if !asked[r.i("id")] {
				unasked[d]++
			}
		}
	}
	out := make([]any, len(all))
	for d, n := range all {
		if n > 0 {
			out[d] = float64(unasked[d]) / float64(n)
		}
	}
	return out, nil
}
