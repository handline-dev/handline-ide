package rpc

import (
	"context"
	"sync"
)

// WriteGate holds writes off and counts the ones running, for every server that shares it. A write passes or is refused under the
// same lock Hold takes, so Drain after Hold waits for every write that passed before it.
type WriteGate struct {
	mu      sync.Mutex
	why     error
	running int
	zero    chan struct{} // closed when running falls to 0; nil while no one waits
}

// Hold refuses every write from now with why; nil takes them again.
func (g *WriteGate) Hold(why error) {
	g.mu.Lock()
	g.why = why
	g.mu.Unlock()
}

// Held is the refusal while writes are held, nil otherwise.
func (g *WriteGate) Held() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.why
}

// Enter lets a write in and counts it, or refuses it while held. A write let in calls Leave once it has committed.
func (g *WriteGate) Enter() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.why != nil {
		return g.why
	}
	g.running++
	return nil
}

func (g *WriteGate) Leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running--; g.running == 0 && g.zero != nil {
		close(g.zero)
		g.zero = nil
	}
}

// Drain waits until no write that was let in is running, or until ctx ends (its error).
func (g *WriteGate) Drain(ctx context.Context) error {
	g.mu.Lock()
	if g.running == 0 {
		g.mu.Unlock()
		return nil
	}
	if g.zero == nil {
		g.zero = make(chan struct{})
	}
	zero := g.zero
	g.mu.Unlock()
	select {
	case <-zero:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
