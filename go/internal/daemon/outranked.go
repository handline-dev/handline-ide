package daemon

import (
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
)

// AskEvery is how often a master asks the owner's other machines whether one of them is master above it: a runner's heartbeat.
const AskEvery = runner.BeatEvery

// lateAfter is how long a pass may take to come before it is late: this machine slept or was stopped in between, so any machine may
// have been made the master meanwhile.
const lateAfter = AskEvery + 5*time.Second

// watchOutranked is how a master learns it was replaced: each AskEvery it asks the doors askDoors picks whether a master above it is
// there (outrankedBy), until it joins one. Its first pass is the start check: Checked closes after it, before any timer or work.
func (d *Daemon) watchOutranked() {
	defer d.wg.Done()
	var checked sync.Once
	defer checked.Do(func() { close(d.master.checked) })
	var last time.Time
	var said string // the last reason a pass asked nobody, logged when it changes
	for first := true; ; first = false {
		now := time.Now()
		if doors, err := nodes.BoardDoors(d.db, d.cfg.Home); err != nil {
			if err.Error() != said {
				said = err.Error()
				d.cfg.Log("master: the owner's machines could not be read, so none was asked: %v; again every %s", err, AskEvery)
			}
		} else {
			said = ""
			all := first || late(now.Round(0).Sub(last.Round(0)), now.Sub(last))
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
		checked.Do(func() { close(d.master.checked) })
		last = time.Now()
		select {
		case <-d.stop:
			return
		case <-time.After(AskEvery):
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
