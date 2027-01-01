package daemon

import (
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
)

// AskEvery is how often a master asks the owner's other machines whether one of them is master above it: a runner's heartbeat.
const AskEvery = runner.BeatEvery

// lateAfter is how long a pass may take to come before it is late: this machine slept or was stopped in between, so any machine may
// have been made the master meanwhile.
const lateAfter = AskEvery + 5*time.Second

// checkWait is how long a computer with no word of its handover looks for the next main computer before it is the main one again, and
// checkEvery how often: the next one restores its copy and starts again in that time.
const (
	checkWait  = 2 * runner.HandoverWait
	checkEvery = 2 * time.Second
)

// holdWhileChecking holds every write while this computer does not know whether the one it handed over to took over.
func (d *Daemon) holdWhileChecking() {
	if d.checking() {
		d.master.hold("this computer is checking whether another took over as the main computer")
	}
}

// checking is whether this computer does not know yet who the main computer is after a handover.
func (d *Daemon) checking() bool { return joined.StandingOf(d.cfg.Home).State == joined.Checking }

// noneFound makes a checking computer the main one again.
func (d *Daemon) noneFound() {
	st := joined.StandingOf(d.cfg.Home)
	if _, err := joined.Step(d.cfg.Home, joined.NoneFound, joined.With{}); err != nil {
		d.cfg.Log("master: the end of the check was not kept: %v", err)
		return
	}
	d.cfg.Log("master: no computer took over, so this one stays the main computer")
	if st.Node != "" {
		d.moveFailed(st.Node, "it did not say it took over, and no newer main computer is there.", st.At)
	}
	d.master.hold("")
}

// watchOutranked is how a master learns it was replaced: each AskEvery it asks the doors askDoors picks whether a master above it is
// there (outrankedBy), until it joins one. Its first pass is the start check: Checked closes after it, before any timer or work. A
// computer checking after a handover asks every one each checkEvery, and Checked waits for the end of that.
func (d *Daemon) watchOutranked() {
	defer d.wg.Done()
	var checked sync.Once
	defer checked.Do(func() { close(d.master.checked) })
	var last time.Time
	since := time.Now() // when this process began to check, or went on after a sleep: checkWait counts from there
	var said string     // the last reason a pass asked nobody, logged when it changes
	for first := true; ; first = false {
		now := time.Now()
		checking := d.checking()
		slept := !first && late(now.Round(0).Sub(last.Round(0)), now.Sub(last))
		if slept {
			since = now
		}
		if doors, err := d.nodes.BoardDoors(); err != nil {
			if err.Error() != said {
				said = err.Error()
				d.cfg.Log("master: the shared devices could not be read, so none was asked: %v; again every %s", err, AskEvery)
			}
		} else {
			said = ""
			all := first || checking || slept
			asks := askDoors(doors, d.nodes.Self, all, func(node string) bool { return !d.nodes.State(node).Up })
			found := make(chan bool, 1)
			go func() { found <- d.outrankedBy(asks) }() // a door that does not answer holds no stop up to its dial's timeout
			select {
			case <-d.stop:
				return
			case joinedOne := <-found:
				if joinedOne {
					return
				}
			}
		}
		if checking && now.Sub(since) >= checkWait { // this pass asked after the wait was over
			d.noneFound()
		}
		wait := AskEvery
		if d.checking() {
			wait = checkEvery
		} else {
			checked.Do(func() { close(d.master.checked) })
		}
		last = time.Now()
		select {
		case <-d.stop:
			return
		case <-time.After(wait):
		}
	}
}

// late is whether a pass came late, by the wall clock or the monotonic one, whichever moved more since the last: macOS stops the
// monotonic clock while the Mac sleeps, and a stopped process sees both move.
func late(wall, mono time.Duration) bool { return max(wall, mono) > lateAfter }

// askDoors is the doors a pass asks: every door but self's when all (the first pass, or a late one), else only those of machines that
// read down, whose link may have been cut while another was made the master.
func askDoors(doors []runner.NodeDoor, self string, all bool, down func(node string) bool) []runner.NodeDoor {
	return slices.DeleteFunc(slices.Clone(doors), func(door runner.NodeDoor) bool {
		return door.Node == self || !all && !down(door.Node)
	})
}
