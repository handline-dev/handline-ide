// Package slowwatch opens a spell when the daemon's answers stay slow for some minutes, records what the machine was doing, and ends it
// when they are fast again.
package slowwatch

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/slowspells"
	"github.com/handline/handline/go/protocol/rpc"
)

// The fixed thresholds. A minute is slow when some counted method averaged slowCall or more; a spell opens at openAfter slow minutes
// within window and ends after quiet without one; a spell that opens within noticeGap of a told one sends no notice; keep spells are
// kept.
const (
	slowCall  = 3 * time.Second
	window    = 10 * time.Minute
	openAfter = 5
	quiet     = 15 * time.Minute
	noticeGap = 6 * time.Hour
	keep      = 20
)

// The figures a snapshot keeps.
const (
	topPrograms   = 5
	namedPrograms = 3
	topMethods    = 5
)

// Watch counts the slow minutes. One goroutine calls Minute, once a minute.
type Watch struct {
	DB db.Q
	// On is the setting slow_watch.
	On func() bool
	// Counts is whether a call of method from client says how fast the daemon is.
	Counts func(method, client string) bool
	// Machine is the load average and the cores; CPU the CPU time the daemon has used since it started.
	Machine func() (load float64, cores int)
	CPU     func() time.Duration
	// Ticks is the slowest stages of a tick that ran long in the last minutes, "" for none.
	Ticks func() string
	// Programs is the processes using the most CPU, most first.
	Programs func() []slowspells.Program
	// Profile starts a CPU profile and answers the file it goes to, "" when none starts; Remove deletes one.
	Profile func() string
	Remove  func(path string)

	recent []minute
	cpu    time.Duration
	cpuAt  int64
}

// minute is one of the last minutes.
type minute struct {
	at     int64
	slow   bool
	locked int
}

// Minute takes the calls answered in the minute that ended at now, and reports whether the spell that is on changed: opened, its
// figures moved, or ended.
func (w *Watch) Minute(lines []rpc.TallyLine, now int64) (bool, error) {
	cpu := w.cpuShare(now)
	cur, open, err := slowspells.Current(w.DB)
	if err != nil {
		return false, err
	}
	if !w.On() {
		w.recent = nil
		if !open {
			return false, nil
		}
		return true, w.end(cur, now)
	}
	methods, worst := w.methods(lines)
	m := minute{at: now, slow: worst >= slowCall}
	for _, l := range lines {
		m.locked += l.Locked
	}
	w.recent = append(slices.DeleteFunc(w.recent, func(r minute) bool { return r.at <= now-int64(window/time.Second) }), m)
	expired := open && now-cur.LastSlow >= int64(quiet/time.Second)
	if expired {
		if err := w.end(cur, now); err != nil {
			return false, err
		}
		open = false
	}
	switch {
	case open && m.slow:
		cur.Latest = w.snapshot(now, cpu, cur.Latest.Locked+m.locked, methods)
		observe(&cur, worst)
		return true, slowspells.Save(w.DB, cur)
	case open && m.locked > 0:
		cur.Latest.Locked += m.locked
		return false, slowspells.Save(w.DB, cur)
	case !open && m.slow:
		first, slow, locked := w.run()
		if slow < openAfter {
			return expired, nil
		}
		return true, w.open(first, w.snapshot(now, cpu, locked, methods), worst)
	}
	return expired, nil
}

// run is the first slow minute in the window, how many there are, and the locked refusals since the first.
func (w *Watch) run() (first int64, slow, locked int) {
	for _, r := range w.recent {
		if r.slow {
			slow++
			first = cmp.Or(first, r.at)
		}
		if slow > 0 {
			locked += r.locked
		}
	}
	return first, slow, locked
}

// methods is the counted methods, the slowest average first, and the slowest average.
func (w *Watch) methods(lines []rpc.TallyLine) ([]slowspells.Method, time.Duration) {
	type sum struct {
		n         int
		took, max time.Duration
	}
	by := map[string]*sum{}
	for _, l := range lines {
		if l.N == 0 || !w.Counts(l.Method, l.Client) {
			continue
		}
		s := by[l.Method]
		if s == nil {
			s = &sum{}
			by[l.Method] = s
		}
		s.n += l.N
		s.took += l.Took
		s.max = max(s.max, l.Max)
	}
	var worst time.Duration
	out := make([]slowspells.Method, 0, len(by))
	for name, s := range by {
		avg := s.took / time.Duration(s.n)
		worst = max(worst, avg)
		out = append(out, slowspells.Method{Method: name, N: s.n, AvgMs: avg.Milliseconds(), MaxMs: s.max.Milliseconds()})
	}
	slices.SortFunc(out, func(a, b slowspells.Method) int {
		return cmp.Or(cmp.Compare(b.AvgMs, a.AvgMs), cmp.Compare(a.Method, b.Method))
	})
	return out[:min(len(out), topMethods)], worst
}

// cpuShare is the percent of one core the daemon used since the last call, 0 at the first.
func (w *Watch) cpuShare(now int64) int {
	used := w.CPU()
	share := 0
	if w.cpuAt != 0 && now > w.cpuAt {
		share = int((used - w.cpu) * 100 / (time.Duration(now-w.cpuAt) * time.Second))
	}
	w.cpu, w.cpuAt = used, now
	return share
}

func (w *Watch) snapshot(now int64, cpu, locked int, methods []slowspells.Method) slowspells.Snapshot {
	load, cores := w.Machine()
	top := w.Programs()
	return slowspells.Snapshot{At: now, Load: load, Cores: cores, DaemonCPU: cpu, Ticks: w.Ticks(), Locked: locked,
		Top: top[:min(len(top), topPrograms)], Methods: methods}
}

// observe sets s's figures from its latest slow minute, which took worst.
func observe(s *slowspells.Spell, worst time.Duration) {
	s.LastSlow = s.Latest.At
	s.Seconds = math.Round(worst.Seconds()*10) / 10
	s.Causes = causes(s.Latest)
	s.Programs = names(s.Latest.Top)
	if s.Seconds > s.WorstSeconds {
		s.Worst, s.WorstSeconds = s.Latest, s.Seconds
	}
}

// causes is why a minute was slow: a locked database, a busy machine (a load over twice its cores with the daemon under one core),
// both, or else Handline itself.
func causes(s slowspells.Snapshot) []string {
	var out []string
	if s.Locked > 0 {
		out = append(out, slowspells.CauseLocked)
	}
	if s.Cores > 0 && s.Load > float64(2*s.Cores) && s.DaemonCPU < 100 {
		out = append(out, slowspells.CauseBusy)
	}
	if out == nil {
		out = []string{slowspells.CauseHandline}
	}
	return out
}

// names is the first few program names, each once, the daemon's own left out.
func names(top []slowspells.Program) []string {
	out := []string{}
	for _, p := range top {
		if p.Name != "handlined" && !slices.Contains(out, p.Name) && len(out) < namedPrograms {
			out = append(out, p.Name)
		}
	}
	return out
}

func (w *Watch) open(first int64, at slowspells.Snapshot, worst time.Duration) error {
	told, err := w.lastTold()
	if err != nil {
		return err
	}
	s := slowspells.Spell{Started: first, Start: at, Latest: at, Quiet: told != 0 && at.At-told < int64(noticeGap/time.Second)}
	observe(&s, worst)
	if s.ID, err = slowspells.Insert(w.DB, s); err != nil {
		return err
	}
	// the profile starts once the spell is kept, so none is left with no spell to delete it with
	if s.Profile = w.Profile(); s.Profile != "" {
		if err := slowspells.Save(w.DB, s); err != nil {
			return err
		}
	}
	return w.prune()
}

// lastTold is when the latest spell that sent a notice opened, 0 when none did.
func (w *Watch) lastTold() (int64, error) {
	all, err := slowspells.List(w.DB)
	if err != nil {
		return 0, err
	}
	for _, s := range all {
		if !s.Quiet {
			return s.Start.At, nil
		}
	}
	return 0, nil
}

// prune deletes the spells over keep, oldest first, with their profiles.
func (w *Watch) prune() error {
	all, err := slowspells.List(w.DB)
	if err != nil || len(all) <= keep {
		return err
	}
	for _, s := range all[keep:] {
		if err := slowspells.Delete(w.DB, s.ID); err != nil {
			return err
		}
		if s.Profile != "" {
			w.Remove(s.Profile)
		}
	}
	return nil
}

func (w *Watch) end(s slowspells.Spell, now int64) error {
	s.Ended = now
	return slowspells.Save(w.DB, s)
}
