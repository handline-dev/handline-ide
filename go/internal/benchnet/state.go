//go:build bench

// Package benchnet gates the network of an isolated bench instance.
package benchnet

import (
	"encoding/json"
	"log"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"
)

type State struct {
	Addresses    []string `json:"addresses"`
	Mode         string   `json:"mode"`
	DelayMS      int      `json:"delayMs"`
	StallEveryMS int      `json:"stallEveryMs"`
	StallMS      int      `json:"stallMs"`
}

type watcher struct {
	mu      sync.Mutex
	state   State
	changed chan struct{}
	parked  []parkedConn
}

type parkedConn struct {
	conn  net.Conn
	relay bool
}

var watchers, warned sync.Map

func watch(file string) *watcher {
	if existing, ok := watchers.Load(file); ok {
		return existing.(*watcher)
	}
	candidate := &watcher{state: Read(file), changed: make(chan struct{})}
	actual, loaded := watchers.LoadOrStore(file, candidate)
	if loaded {
		return actual.(*watcher)
	}
	go func() {
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			state := Read(file)
			candidate.mu.Lock()
			if !reflect.DeepEqual(state, candidate.state) {
				kept := candidate.parked[:0]
				for _, parked := range candidate.parked {
					if state.Blocked(parked.relay) {
						kept = append(kept, parked)
					} else {
						_ = parked.conn.Close()
					}
				}
				clear(candidate.parked[len(kept):])
				candidate.parked = kept
				candidate.state = state
				close(candidate.changed)
				candidate.changed = make(chan struct{})
			}
			candidate.mu.Unlock()
		}
	}()
	return candidate
}

// park holds the raw connection until the path recovers, hiding a local close
// from its peer while the network is cut. Process exit closes parked sockets.
func park(conn net.Conn, relay bool) bool {
	watcher := watch(os.Getenv("HANDLINE_BENCH_NET"))
	watcher.mu.Lock()
	defer watcher.mu.Unlock()
	if !watcher.state.Blocked(relay) {
		return false
	}
	watcher.parked = append(watcher.parked, parkedConn{conn: conn, relay: relay})
	return true
}

func current() (State, <-chan struct{}) {
	watcher := watch(os.Getenv("HANDLINE_BENCH_NET"))
	watcher.mu.Lock()
	defer watcher.mu.Unlock()
	return watcher.state, watcher.changed
}

func Current() State { state, _ := current(); return state }

func Read(file string) State {
	if file == "" {
		return State{Mode: "online"}
	}
	var data []byte
	var err error
	if !filepath.IsAbs(file) || filepath.Base(file) != "bench-net.json" {
		err = os.ErrInvalid
	} else {
		data, err = os.ReadFile(file)
	}
	var state State
	if err != nil || json.Unmarshal(data, &state) != nil {
		if _, loaded := warned.LoadOrStore(file, true); !loaded {
			log.Printf("bench network state unavailable: %s", file)
		}
		return State{Mode: "offline"}
	}
	return state
}

func (state State) Blocked(relay bool) bool {
	return state.Mode == "offline" || state.Mode == "relay-only" && !relay
}
