package chatrelay

import (
	"bufio"
	"encoding/json"
	"net"
	"sync"
	"sync/atomic"

	"github.com/handline/handline/go/agentctl/holder"
)

// acks carries one reader's acknowledgements to the runner: the last one goes to the stream read now, one call at a time.
type acks struct {
	r     *relay
	acked atomic.Int64
	now   chan struct{}

	streamMu sync.Mutex
	stream   string

	mu   sync.Mutex
	told int64
}

// take reads c's acks until c ends, then closes gone.
func (a *acks) take(c net.Conn, br *bufio.Reader, gone chan<- struct{}) {
	defer close(gone)
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			c.Close()
			return
		}
		var req holder.Request
		if json.Unmarshal(line, &req) != nil || req.Ack <= a.acked.Load() {
			continue
		}
		a.acked.Store(req.Ack)
		a.wake()
	}
}

func (a *acks) wake() {
	select {
	case a.now <- struct{}{}:
	default:
	}
}

// forward tells the runner each ack as it comes, until over.
func (a *acks) forward(over <-chan struct{}) {
	for {
		select {
		case <-a.now:
		case <-over:
			return
		}
		a.streamMu.Lock()
		id := a.stream
		a.streamMu.Unlock()
		a.tell(id)
	}
}

// on takes id as the stream read now, "" for none; an ack c sent while no stream was read goes now.
func (a *acks) on(id string) {
	a.streamMu.Lock()
	a.stream = id
	a.streamMu.Unlock()
	if id != "" {
		a.wake()
	}
}

// tell sends the last ack c sent to stream id, once.
func (a *acks) tell(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n := a.acked.Load(); id != "" && n > a.told {
		if _, err := a.r.m.Runners.Call(a.r.node, "runner.chat.ack", map[string]any{"stream": id, "seq": n}); err == nil {
			a.told = n
		}
	}
}
