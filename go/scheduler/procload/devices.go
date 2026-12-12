package procload

import (
	"database/sql"
	"sync"
	"time"

	"github.com/handline/handline/go/data/deviceminutes"
)

// Devices rolls each device's whole-machine CPU up by the minute into device_minutes: the master's from its own samples, a
// runner's from its heartbeats. Add only keeps the reading in memory, so a caller may hold its own lock; Flush writes each minute
// that has ended. A minute with no reading (the device offline or asleep) gets no row.
type Devices struct {
	DB  *sql.DB
	Log func(string)

	mu       sync.Mutex
	acc      map[deviceMinute]*deviceAcc
	lastPrun int64 // Flush has one caller, the daemon's loop
}

// deviceGrace is how long after a minute ends a reading of it may still come (a heartbeat taken in it, or a sample begun in it, kept
// late), so Flush writes the minute whole once.
const deviceGrace = 30

type deviceMinute struct {
	node   string
	minute int64
}

type deviceAcc struct {
	n         int
	sum, peak float64
	cores     int
}

// Add keeps pct (percent of the whole machine) read on node at at (epoch seconds), a machine of cores cores; a reading with no cores
// (a runner that sent no load) is no reading.
func (d *Devices) Add(node string, at int64, pct float64, cores int) {
	if d == nil || cores <= 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.acc == nil {
		d.acc = map[deviceMinute]*deviceAcc{}
	}
	k := deviceMinute{node, at - at%60}
	a := d.acc[k]
	if a == nil {
		a = &deviceAcc{}
		d.acc[k] = a
	}
	a.n++
	a.sum += pct
	a.peak = max(a.peak, pct)
	a.cores = max(a.cores, cores)
}

// Flush writes every minute that ended deviceGrace before now, with whether its device is On now, and prunes rows older than Retain
// once an hour.
func (d *Devices) Flush(now int64) {
	if d == nil || d.DB == nil {
		return
	}
	d.mu.Lock()
	ended := map[deviceMinute]deviceAcc{}
	for k, a := range d.acc {
		if k.minute+60 <= now-deviceGrace {
			ended[k] = *a
			delete(d.acc, k)
		}
	}
	d.mu.Unlock()
	for k, a := range ended {
		if err := deviceminutes.Keep(d.DB, k.minute, k.node, a.sum/float64(a.n), a.peak, a.cores); err != nil {
			d.log(err)
		}
	}
	if now-d.lastPrun >= 3600 {
		d.lastPrun = now
		if err := deviceminutes.Prune(d.DB, now-int64(Retain/time.Second)); err != nil {
			d.log(err)
		}
	}
}

func (d *Devices) log(err error) {
	if d.Log != nil {
		d.Log("procload: device minutes: " + err.Error())
	}
}
