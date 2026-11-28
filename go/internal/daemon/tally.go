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

// tallyLoop logs, once a minute, which calls the servers spent their time on: "calls last minute: 120 calls 9.3s: agents.list app 38 5.1s, ...".
func (d *Daemon) tallyLoop() {
	defer d.wg.Done()
	t := time.NewTicker(tallyEvery)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		if line, ok := tallyLine(d.tally.Take()); ok {
			d.cfg.Log("calls last minute: %s", line)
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
