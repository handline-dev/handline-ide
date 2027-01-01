package chatport

import (
	"context"
	"errors"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
)

var errRetryWindow = errors.New("the holder may have forgotten this uncertain write")

// retry repeats the same bound write only while it is within the holder's deduplication window. A definite failure on a later try
// says nothing of the first uncertain attempt, so it remains watched.
func (p *Port) retry(agent, op, uuid, instance string, generation, before uint64, line []byte) {
	p.mu.Lock()
	ctx := p.ctx
	if p.stopping || ctx == nil {
		p.mu.Unlock()
		return
	}
	p.wg.Add(1)
	p.mu.Unlock()
	go func() {
		defer p.wg.Done()
		delay := 100 * time.Millisecond
		for {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			p.mu.Lock()
			s := p.state(agent)
			p.mu.Unlock()
			s.writeMu.Lock()
			p.mu.Lock()
			keep := s.bound && s.generation == generation && s.instance == instance && s.ops[uuid] == op && s.writes-before <= 128
			p.mu.Unlock()
			if !keep || ctx.Err() != nil {
				s.writeMu.Unlock()
				return
			}
			err := p.answerWrite(p.Socket(agent), instance, line)
			s.writeMu.Unlock()
			if err == nil || errors.Is(err, holder.ErrReplaced) {
				return
			}
			delay = min(delay*2, 5*time.Second)
		}
	}()
}

// writeAsk shares the holder's write order with messages so their retry window counts permission answers as well.
func (p *Port) writeAsk(a, instance string, line []byte) error {
	var before uint64
	first := true
	return p.writeAskWithin(a, instance, line, &before, &first)
}

func (p *Port) writeAskWithin(a, instance string, line []byte, before *uint64, first *bool) error {
	p.mu.Lock()
	s := p.state(a)
	p.mu.Unlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	p.mu.Lock()
	if p.stopping || p.ctx != nil && p.ctx.Err() != nil {
		p.mu.Unlock()
		return context.Canceled
	}
	if instance != "" && (!s.bound || s.instance != instance) {
		p.mu.Unlock()
		return holder.ErrReplaced
	}
	if !s.proven || s.legacy && !s.reading {
		p.mu.Unlock()
		return errors.New("the holder connection is not known")
	}
	legacy := s.legacy
	if *first {
		*before, *first = s.writes, false
		s.writes++
	} else if s.writes-*before > 128 {
		p.mu.Unlock()
		return errRetryWindow
	}
	p.mu.Unlock()
	if legacy {
		return p.write(p.Socket(a), line)
	}
	return p.answerWrite(p.Socket(a), instance, line)
}

// plainWrite shares the relay's bounded cache with bound writes, so each distinct plain line also advances the retry window.
func (p *Port) plainWrite(a string, line []byte) error {
	p.mu.Lock()
	if p.stopping {
		p.mu.Unlock()
		return context.Canceled
	}
	s := p.state(a)
	p.wg.Add(1)
	p.mu.Unlock()
	defer p.wg.Done()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	p.mu.Lock()
	if p.stopping || p.ctx != nil && p.ctx.Err() != nil {
		p.mu.Unlock()
		return context.Canceled
	}
	s.writes++
	p.mu.Unlock()
	return p.write(p.Socket(a), line)
}

// runContext is the watch's lifetime; standalone tests can start a watch without a full Run loop.
func (p *Port) runContext(ctx context.Context) {
	p.mu.Lock()
	if p.ctx == nil {
		p.ctx = ctx
	}
	p.mu.Unlock()
}
