package daemon

import (
	"crypto/rand"
	"encoding/json"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

const deviceAskTTL = 10 * time.Minute
const deviceAskLimit = 5

type deviceAsk struct {
	id, person, peer, publicKey, server, cluster string
	connection                                   *rpc.Conn
	pairing                                      devices.Redeeming
	commitment, challenge, mainKey, newKey       [32]byte
	expires                                      time.Time
	timer                                        *time.Timer
	code                                         string
	busy, waiting                                bool
	retire                                       []string
	done                                         chan struct{}
	result                                       map[string]any
}

type deviceAsks struct {
	mu          sync.Mutex
	connections map[*rpc.Conn]*deviceAsk
	people      map[string]*deviceAsk
	kept        devices.Kept
	changed     func(string)
	now         func() time.Time
}

func newDeviceAsks(kept devices.Kept, changed func(string)) *deviceAsks {
	return &deviceAsks{
		connections: make(map[*rpc.Conn]*deviceAsk),
		people:      make(map[string]*deviceAsk),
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
	if ask.code != "" {
		asks.changed(ask.person)
	}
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
