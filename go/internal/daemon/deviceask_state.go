package daemon

import (
	"crypto/rand"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

const deviceAskTTL = 10 * time.Minute
const deviceAskLimit = 5
const deviceAskHistoryTTL = 24 * time.Hour
const deviceAskHistoryLimit = 5

type deviceAsk struct {
	id, person, email, peer, publicKey, server, cluster string
	connection                                          *rpc.Conn
	pairing                                             devices.Redeeming
	commitment, challenge, mainKey, newKey              [32]byte
	expires                                             time.Time
	timer                                               *time.Timer
	code                                                string
	phones                                              []string
	delivery                                            *push.Delivery
	busy, waiting                                       bool
	retire                                              []string
	done                                                chan struct{}
	result                                              map[string]any
	by, device                                          string // who decided it and on which device, once one has
}

func (ask *deviceAsk) noticeID() string { return "device_ask:" + ask.id }

type deviceAskRow struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
	State string    `json:"state"`
	At    time.Time `json:"at"`
	Code  string    `json:"code,omitempty"`

	by, device string // who settled it and on which device, when a person did
}

type deviceAsks struct {
	mu          sync.Mutex
	connections map[*rpc.Conn]*deviceAsk
	people      map[string]*deviceAsk
	settled     map[string][]deviceAskRow
	kept        devices.Kept
	changed     func(string)
	notify      func(push.Note)
	now         func() time.Time
}

func newDeviceAsks(kept devices.Kept, changed func(string)) *deviceAsks {
	return &deviceAsks{
		connections: make(map[*rpc.Conn]*deviceAsk),
		people:      make(map[string]*deviceAsk),
		settled:     make(map[string][]deviceAskRow),
		kept:        kept,
		changed:     changed,
		now:         time.Now,
	}
}

func (asks *deviceAsks) start(ask *deviceAsk) error {
	asks.mu.Lock()
	defer asks.mu.Unlock()
	now := asks.now()
	if asks.connections[ask.connection] != nil {
		return askRefused()
	}
	if old := asks.people[ask.person]; old != nil {
		if now.Before(old.expires) {
			return rpc.Refused("this person already has a device approval open", "ask_open", "")
		}
		asks.finish(old, "expired", nil)
	}
	if err := asks.recordStart(ask.person, now); err != nil {
		return err
	}
	ask.id = rand.Text()
	ask.expires = now.Add(deviceAskTTL)
	ask.done = make(chan struct{})
	asks.connections[ask.connection] = ask
	asks.people[ask.person] = ask
	ask.timer = time.AfterFunc(deviceAskTTL, func() {
		asks.mu.Lock()
		defer asks.mu.Unlock()
		asks.finish(ask, "expired", nil)
	})
	return nil
}

// recordStart keeps just the recent timestamps so restarting the daemon doesn't reset the limit.
func (asks *deviceAsks) recordStart(person string, now time.Time) error {
	name := "device-ask-starts-" + person
	var history []int64
	if raw, ok := asks.kept.Get(accountsrv.NS, name); ok {
		if err := json.Unmarshal([]byte(raw), &history); err != nil {
			return err
		}
	}
	recent := history[:0]
	for _, at := range history {
		if at > now.Add(-deviceAskTTL).UnixNano() {
			recent = append(recent, at)
		}
	}
	if len(recent) >= deviceAskLimit {
		return rpc.Refused("too many device approval requests", "attempt_limit", "")
	}
	value, err := json.Marshal(append(recent, now.UnixNano()))
	if err != nil {
		return err
	}
	return asks.kept.Put(accountsrv.NS, name, string(value))
}

func (asks *deviceAsks) disconnect(ask *deviceAsk) []string {
	asks.mu.Lock()
	defer asks.mu.Unlock()
	delete(asks.connections, ask.connection)
	asks.finish(ask, "ended", nil)
	return ask.retire
}

// finish settles ask and wakes its one waiter. The caller holds mu.
func (asks *deviceAsks) finish(ask *deviceAsk, state string, grant map[string]any) {
	if ask.result != nil {
		return
	}
	ask.timer.Stop()
	delete(asks.people, ask.person)
	ask.result = map[string]any{"state": state}
	if grant != nil {
		ask.result["grant"] = grant
	}
	close(ask.done)
	if ask.delivery != nil {
		asks.notify(push.Note{Withdraw: ask.noticeID(), Silent: true, Person: ask.person, KeepBadge: true, Delivery: ask.delivery})
	}
	if ask.code != "" {
		at := asks.now()
		rowState, by, device := state, ask.by, ask.device
		if state != "approved" && state != "refused" {
			by, device = "", "" // nobody settled it: it ended or ran out
		}
		if state == "expired" || state == "ended" && !at.Before(ask.expires) {
			at, rowState, by, device = ask.expires, "ended", "", "" // nobody settled it
		}
		for person := range asks.settled {
			asks.recent(person, at)
		}
		rows := append(asks.settled[ask.person], deviceAskRow{
			ID: ask.id, Name: ask.pairing.Name, Email: ask.email, State: rowState, At: at.UTC(), by: by, device: device,
		})
		if len(rows) > deviceAskHistoryLimit {
			rows = slices.Delete(rows, 0, len(rows)-deviceAskHistoryLimit)
		}
		asks.settled[ask.person] = rows
		asks.changed(ask.person)
	}
}

// recent prunes one person's settled rows. The caller holds mu.
func (asks *deviceAsks) recent(person string, now time.Time) []deviceAskRow {
	rows := slices.DeleteFunc(asks.settled[person], func(row deviceAskRow) bool {
		return !row.At.After(now.Add(-deviceAskHistoryTTL))
	})
	if len(rows) == 0 {
		delete(asks.settled, person)
	} else {
		asks.settled[person] = rows
	}
	return rows
}

func (asks *deviceAsks) rows(person string) []deviceAskRow {
	asks.mu.Lock()
	defer asks.mu.Unlock()
	now := asks.now()
	out := make([]deviceAskRow, 0, 1+deviceAskHistoryLimit)
	if ask := asks.people[person]; ask != nil {
		if !now.Before(ask.expires) {
			asks.finish(ask, "expired", nil)
		} else if ask.code != "" {
			out = append(out, deviceAskRow{
				ID: ask.id, Name: ask.pairing.Name, Email: ask.email,
				State: "waiting", At: ask.expires.UTC(), Code: ask.code,
			})
		}
	}
	for _, row := range slices.Backward(asks.recent(person, now)) {
		out = append(out, row)
	}
	return out
}

func (asks *deviceAsks) endPerson(person string) {
	asks.mu.Lock()
	defer asks.mu.Unlock()
	if ask := asks.people[person]; ask != nil {
		asks.finish(ask, "ended", nil)
	}
}

func askRefused() error {
	return rpc.Refused("start a new device approval", "device_ask", "")
}
