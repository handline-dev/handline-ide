// Package traffic counts what the network doors carry to and from each device, per message, without reading what a message says:
// by the kind of device and the kind of traffic, totalled per hour in traffic_hours.
package traffic

import (
	"database/sql"
	"sync"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/portpipe"
)

// The kinds of device on the other end of a connection. All is every kind together, kept apart so its peak is the cluster's own.
const (
	Computer = "computer" // another machine of the cluster (a Mac or a server)
	App      = "app"      // an app window: the desktop app or the web app
	Phone    = "phone"
	Other    = "other" // a device that named no kind, or a connection before its hello
	All      = "all"
)

// The kinds of traffic. Screen is what never crosses the relay: the live screens and the agents' web pages.
const (
	Screen = "screen"
	Rest   = "rest"
)

// DeviceKind is the kind of device a devices.kind names.
func DeviceKind(kind string) string {
	switch kind {
	case "mac", "server":
		return Computer
	case "desktop", "web":
		return App
	case "ios", "android":
		return Phone
	}
	return Other
}

type key struct {
	hour            int64
	device, traffic string
}

type cell struct {
	msgsIn, msgsOut, bytesIn, bytesOut int64
	peak                               int64
	sec, secBytes                      int64 // the second being counted and its bytes so far
}

// Meter keeps the counts not yet written. Its zero value is ready.
type Meter struct {
	flush sync.Mutex // one Flush at a time
	mu    sync.Mutex
	cells map[key]*cell
	now   func() time.Time
}

func (m *Meter) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

// Way is which way a message went: In when the device sent it, Out when it was sent to the device.
type Way int

const (
	In Way = iota
	Out
)

// Add counts one message of n bytes on a connection to a device of kind device (one of the kinds above).
func (m *Meter) Add(device, traffic string, way Way, n int) {
	if m == nil {
		return
	}
	t := m.clock()
	sec := t.Unix()
	hour := sec - sec%3600
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cells == nil {
		m.cells = map[key]*cell{}
	}
	for _, d := range [2]string{device, All} {
		k := key{hour, d, traffic}
		c := m.cells[k]
		if c == nil {
			c = &cell{}
			m.cells[k] = c
		}
		if way == In {
			c.msgsIn++
			c.bytesIn += int64(n)
		} else {
			c.msgsOut++
			c.bytesOut += int64(n)
		}
		if c.sec != sec {
			c.sec, c.secBytes = sec, 0
		}
		c.secBytes += int64(n)
		c.peak = max(c.peak, c.secBytes)
	}
}

// Flush adds what was counted since the last flush to traffic_hours. What it could not write stays to be written next time; an
// hour that has ended is forgotten once written.
func (m *Meter) Flush(db *sql.DB) error {
	if m == nil {
		return nil
	}
	m.flush.Lock()
	defer m.flush.Unlock()
	m.mu.Lock()
	hour := m.clock().Unix() / 3600 * 3600
	taken := make(map[key]cell, len(m.cells))
	for k, c := range m.cells {
		switch {
		case c.msgsIn+c.msgsOut > 0:
			taken[k] = *c
		case k.hour < hour:
			delete(m.cells, k) // an ended hour with nothing left to write
		}
	}
	m.mu.Unlock()
	if len(taken) == 0 {
		return nil
	}
	rows := make([]dbpkg.TrafficHour, 0, len(taken))
	for k, c := range taken {
		rows = append(rows, dbpkg.TrafficHour{Hour: k.hour, Device: k.device, Traffic: k.traffic, MsgsIn: c.msgsIn, MsgsOut: c.msgsOut,
			BytesIn: c.bytesIn, BytesOut: c.bytesOut, PeakBps: c.peak})
	}
	if err := dbpkg.AddTrafficHours(db, rows); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, w := range taken {
		c := m.cells[k]
		c.msgsIn -= w.msgsIn
		c.msgsOut -= w.msgsOut
		c.bytesIn -= w.bytesIn
		c.bytesOut -= w.bytesOut
		c.peak = c.secBytes // the second in hand may still grow past what was written
		if k.hour < hour && c.msgsIn+c.msgsOut == 0 {
			delete(m.cells, k)
		}
	}
	return nil
}

// Pipe counts the messages of an agent's web page carried to a device of kind device.
func (m *Meter) Pipe(device string) portpipe.Meter {
	return portpipe.Meter{In: func(n int) { m.Add(device, Screen, In, n) }, Out: func(n int) { m.Add(device, Screen, Out, n) }}
}
