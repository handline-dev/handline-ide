package tick

import (
	"fmt"
	"time"
)

// Loop is the daemon's tick loop. The lock, database, socket and signal handling around it belong to whoever builds the daemon: it
// is handed Stop, closed on SIGINT/SIGTERM, and returns once the tick in hand has finished.
type Loop struct {
	Tick *Tick
	Log  func(string)
	Dev  *DevMode // nil: no dev mode
	Stop <-chan struct{}
	// Why is what closed Stop ("terminated signal received", "stdin closed"), named in the loop's last line; nil names nothing.
	Why func() string
	// Signalled reports whether Stop was a real signal, which wins over a restart still being decided.
	Signalled func() bool
	// Housekeeping runs after each tick (fd check, log rotation), but not after one a stop came during; one that fails is logged and does
	// not stop the daemon.
	Housekeeping []NamedSweep
	// MaxTicks counts this process's own ticks, 0 for no limit: a restart starts the count over.
	MaxTicks int
	Sleep    func(time.Duration) bool // false when Stop came first; nil waits on Stop
	// Wake runs the reconcile sweep alone between ticks, so a session that ended is recorded at once rather than at the next tick.
	Wake <-chan struct{}
	// Act carries agents to supervise at once between ticks (Tick.SuperviseNow); nil carries none.
	Act *Acts
}

func (l *Loop) sleep(d time.Duration) bool {
	if l.Sleep != nil {
		return l.Sleep(d)
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		select {
		case <-l.Stop:
			return false
		case <-timer.C:
			return true
		case <-l.Wake:
			l.Tick.Sweep()
		case <-l.Act.Ready():
			l.Tick.SuperviseNow(l.Act.Take())
		}
	}
}

func (l *Loop) stopped() bool {
	select {
	case <-l.Stop:
		return true
	default:
		return false
	}
}

// Run ticks until stopped and reports whether the daemon should now restart onto a changed executable.
func (l *Loop) Run() (restart bool) {
	ticks, why := 0, ""
	for !l.stopped() {
		if _, err := l.Tick.Run(); err != nil {
			l.Log(fmt.Sprintf("tick failed: %v", err))
		}
		ticks++
		if l.stopped() { // housekeeping can wait for the next start: the orphan scan alone takes seconds on a loaded machine
			break
		}
		for _, h := range l.Housekeeping {
			if l.stopped() {
				break
			}
			if err := h.Run(l.Tick.Q, l.Tick.Now()); err != nil {
				l.Log(fmt.Sprintf("%s failed: %v", h.Name, err))
			}
		}
		if l.Dev != nil && l.Dev.ShouldRestart() {
			if l.Signalled != nil && l.Signalled() {
				l.Log("dev-mode: restart skipped - a stop signal arrived during the check")
			} else {
				return true
			}
		}
		if l.MaxTicks > 0 && ticks >= l.MaxTicks {
			why = "the tick limit"
			break
		}
		if !l.sleep(PollS * time.Second) {
			break
		}
	}
	if why == "" && l.Why != nil {
		why = l.Why()
	}
	line := fmt.Sprintf("stopped after %d tick(s)", ticks)
	if why != "" {
		line += ": " + why
	}
	l.Log(line)
	return false
}
