package daemon

import (
	"time"

	"github.com/handline/handline/go/internal/runner"
)

// dropsSweepLoop removes, at the start and on each look until the daemon closes, the files dropped on windows here that closed.
func (d *Daemon) dropsSweepLoop() {
	defer d.wg.Done()
	t := time.NewTicker(runner.BeatEvery)
	defer t.Stop()
	for {
		d.tchan.SweepDrops()
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
	}
}
