package chatport

import (
	"context"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/holder"
)

func (p *Port) read(ctx context.Context, a string, chat agent.Chat, r *holder.Reader) {
	defer p.endRead(a, r)
	for ctx.Err() == nil {
		rec, err := r.Next()
		if err != nil || ctx.Err() != nil {
			return
		}
		p.mu.Lock()
		s := p.state(a)
		instance, node, legacy := s.instance, s.node, s.legacy
		p.mu.Unlock()
		if rec.ID != "" && instance != "" && rec.ID != instance {
			_ = p.settle(ctx, a)
			return
		}
		if rec.ID != "" && instance == "" {
			if err := p.bind(a, node, rec.ID, legacy); err != nil {
				return
			}
		}
		if rec.Holder == "exit" {
			if ctx.Err() == nil {
				_ = r.Ack(rec.Seq)
				_ = p.settle(ctx, a)
			}
			return
		}
		if !p.rows(ctx, a, chat, rec) || ctx.Err() != nil {
			return
		}
		p.handle(a, chat, rec)
		p.mu.Lock()
		p.state(a).seen = rec.Seq
		p.mu.Unlock()
		if ctx.Err() == nil {
			p.ack(a)
		}
	}
}

// A transient reader loss does not settle sends. Ask records were not acknowledged and are read again on the next connection.
func (p *Port) endRead(a string, r *holder.Reader) {
	p.mu.Lock()
	s := p.state(a)
	if s.reader == r {
		s.reading, s.reader = false, nil
	}
	asks := s.asks
	s.asks = map[string]*pendingAsk{}
	p.mu.Unlock()
	for _, ask := range asks {
		ask.cancel(agent.ErrAskHeld)
	}
}

// settle only changes a binding after its durable marker is cleared. In-flight first writes settle themselves when they return.
func (p *Port) settle(ctx context.Context, a string) error {
	p.mu.Lock()
	s := p.state(a)
	if !s.bound {
		p.mu.Unlock()
		return nil
	}
	s.bound = false
	s.settling = true
	waits := make([]<-chan struct{}, 0, len(s.inflight))
	for _, done := range s.inflight {
		waits = append(waits, done)
	}
	for _, done := range s.heldWrites {
		waits = append(waits, done)
	}
	p.mu.Unlock()
	failed := func(err error) error {
		p.mu.Lock()
		s.bound = true
		s.settling = false
		p.mu.Unlock()
		return err
	}
	for _, done := range waits {
		select {
		case <-done:
		case <-ctx.Done():
			return failed(ctx.Err())
		}
	}
	p.mu.Lock()
	var lost []string
	for _, op := range s.ops {
		lost = append(lost, op)
	}
	unsent := append([]held(nil), s.held...)
	p.mu.Unlock()
	const written = true
	for _, op := range lost {
		if err := p.settleFailed(ctx, a, op, "another session took its place before it confirmed the message", written); err != nil {
			return failed(err)
		}
	}
	const held = false
	for _, h := range unsent {
		if err := p.settleFailed(ctx, a, h.op, "the session ended while the message waited for its turn", held); err != nil {
			return failed(err)
		}
	}
	if p.SaveBinding != nil {
		if err := p.SaveBinding(a, ""); err != nil {
			return failed(err)
		}
	}
	p.mu.Lock()
	s.generation++
	s.settling = false
	for uuid, op := range s.ops {
		delete(s.ops, uuid)
		delete(s.receipts, op)
	}
	s.held = nil
	for _, h := range unsent {
		delete(s.receipts, h.op)
	}
	s.instance, s.node, s.legacy, s.proven = "", "", false, false
	s.ready, s.active = false, map[string]bool{}
	s.state, s.tasks, s.tasksKnown, s.limit = "", nil, false, agent.Limit{}
	s.seen, s.ackedFor = 0, 0
	p.mu.Unlock()
	return nil
}

func (p *Port) settleFailed(ctx context.Context, a, op, why string, written bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.SettleFailed != nil {
		return p.SettleFailed(a, op, why, written)
	}
	p.failed(a, op, why, written)
	return nil
}

func (p *Port) stopReaders() {
	p.mu.Lock()
	p.stopping = true
	var readers []*holder.Reader
	var asks []*pendingAsk
	for _, s := range p.agents {
		if s.reader != nil {
			readers = append(readers, s.reader)
		}
		for _, ask := range s.asks {
			asks = append(asks, ask)
		}
	}
	p.mu.Unlock()
	for _, ask := range asks {
		ask.cancel(agent.ErrAskHeld)
	}
	for _, reader := range readers {
		_ = reader.Close()
	}
	p.wg.Wait()
}
