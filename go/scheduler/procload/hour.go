package procload

// Hour is a machine's busy share over the last hour: the mean of its minutes, each the mean of the readings in it. A minute with
// no reading (the machine offline) counts for nothing. The zero value is ready; it is not safe for concurrent use.
type Hour struct {
	mins []hourMin
}

type hourMin struct {
	minute int64
	sum    float64
	n      int
}

// Add keeps pct (percent of the whole machine) read at at (epoch seconds), and drops minutes older than an hour.
func (h *Hour) Add(at int64, pct float64) {
	m := at / 60
	if k := len(h.mins); k > 0 && h.mins[k-1].minute == m {
		h.mins[k-1].sum += pct
		h.mins[k-1].n++
	} else if k == 0 || h.mins[k-1].minute < m {
		h.mins = append(h.mins, hourMin{minute: m, sum: pct, n: 1})
	}
	h.drop(at)
}

func (h *Hour) drop(now int64) {
	i := 0
	for i < len(h.mins) && h.mins[i].minute <= now/60-60 {
		i++
	}
	if i > 0 {
		h.mins = append(h.mins[:0:0], h.mins[i:]...)
	}
}

// Share is the busy share over the hour before now; ok false when no reading came in it.
func (h *Hour) Share(now int64) (pct float64, ok bool) {
	var sum float64
	n := 0
	for _, m := range h.mins {
		if m.minute > now/60-60 && m.minute <= now/60 {
			sum += m.sum / float64(m.n)
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}

// BusyHour is this machine's busy share over the hour before now, from its samples (Busy's figure); ok false before one.
func (t *Tracker) BusyHour(now int64) (float64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.hour.Share(now)
}

// MinutesAtOrOver is how many minutes of the hour before now were at or over pct on average.
func (h *Hour) MinutesAtOrOver(now int64, pct float64) int {
	n := 0
	for _, m := range h.mins {
		if m.minute > now/60-60 && m.minute <= now/60 && m.sum/float64(m.n) >= pct {
			n++
		}
	}
	return n
}

// MinutesAtOrOver is how many minutes of the hour before now this machine was at or over pct (Hour.MinutesAtOrOver).
func (t *Tracker) MinutesAtOrOver(now int64, pct float64) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.hour.MinutesAtOrOver(now, pct)
}
