package daemon

import (
	"os"
	"path/filepath"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/internal/slowwatch"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/tick"
)

// slowWatch is the daemon's slowness watch, over the calls of people's apps and hl: a runner's link carries calls that wait on
// its machine.
func (d *Daemon) slowWatch() *slowwatch.Watch {
	return &slowwatch.Watch{
		DB: d.db,
		On: func() bool { return settingsreg.On(d.cfg.Home, "slow_watch") },
		Counts: func(method, client string) bool {
			return client != runner.Client && !hlclient.WaitsByDesign(method)
		},
		Machine: func() (float64, int) {
			if d.cfg.Load == nil {
				return 0, 0
			}
			if m := d.cfg.Load.LatestMachine(); m != nil {
				return m.Load1, m.Cores
			}
			return 0, 0
		},
		CPU: tick.ProcessCPU,
		Ticks: func() string {
			if d.cfg.SlowTick == nil {
				return ""
			}
			return d.cfg.SlowTick()
		},
		Programs: slowwatch.TopPrograms,
		Profile:  d.profileSlow,
		Remove: func(path string) {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				d.cfg.Log("slow watch: %v", err)
			}
		},
	}
}

// watchSlow gives the watch a minute's calls, and tells the status when the spell that is on changed.
func (d *Daemon) watchSlow(w *slowwatch.Watch, lines []rpc.TallyLine, now time.Time) {
	changed, err := w.Minute(lines, now.Unix())
	if err != nil {
		d.cfg.Log("slow watch: %v", err)
	}
	if changed {
		d.statusChanged()
	}
}

// profileSlow starts a CPU profile under the home's logs, and answers the file it goes to.
func (d *Daemon) profileSlow() string {
	dir := filepath.Join(d.cfg.Home, "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		d.cfg.Log("slow watch: %v", err)
		return ""
	}
	path := filepath.Join(dir, "slow-"+time.Now().Format("20060102-150405")+".pprof")
	finish, err := housekeeping.StartCPUProfile(path)
	if err != nil {
		d.cfg.Log("slow watch: cpu profile: %v", err)
		return ""
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.cfg.Log("slow watch: %s", finish(housekeeping.ProfileFor, d.stop))
	}()
	return path
}
