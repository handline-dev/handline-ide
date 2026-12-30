package daemon

import (
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// tallyEvery is how often the calls the servers answered are logged; a minute whose calls took less than tallyQuiet logs nothing.
const (
	tallyEvery = time.Minute
	tallyQuiet = time.Second
)

// tallyLoop logs, once a minute, which calls the servers spent their time on: "calls last minute: 120 calls 9.3s: agents.list app 38 5.1s, ...";
// gives them to the slowness watch, and writes the traffic the network doors carried.
func (d *Daemon) tallyLoop() {
	defer d.wg.Done()
	t := time.NewTicker(tallyEvery)
	defer t.Stop()
	watch := d.slowWatch()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		lines := d.tally.Take()
		if line, ok := tallyLine(lines); ok {
			d.cfg.Log("calls last minute: %s", line)
		}
		d.watchSlow(watch, lines, time.Now())
		if err := d.traffic.Flush(d.db); err != nil {
			d.cfg.Log("the traffic counted could not be written: %v", err)
		}
	}
}

func tallyLine(lines []rpc.TallyLine) (string, bool) {
	var took time.Duration
	for _, l := range lines {
		took += l.Took
	}
	if took < tallyQuiet {
		return "", false
	}
	return rpc.Line(lines, 8), true
}
