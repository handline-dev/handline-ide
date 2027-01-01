package chatport

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/holder"
)

type binding struct {
	Instance string `json:"instance"`
	Node     string `json:"node"`
}

// restore loads a binding before the first write or a restart's rewatch. An error leaves it unbound for the next tick to retry.
func (p *Port) restore(a string) (bool, error) {
	p.mu.Lock()
	s := p.state(a)
	if s.loaded {
		bound := s.bound || s.settling
		p.mu.Unlock()
		return bound, nil
	}
	p.mu.Unlock()
	var instance, node string
	var err error
	if p.LoadBinding != nil {
		var raw string
		raw, err = p.LoadBinding(a)
		if err == nil && raw != "" {
			var saved binding
			if err = json.Unmarshal([]byte(raw), &saved); err == nil {
				instance, node = saved.Instance, saved.Node
			}
		}
	}
	if err != nil {
		return false, err
	}
	p.mu.Lock()
	if !s.loaded {
		s.loaded = true
		if instance != "" {
			s.bound, s.instance, s.node = true, instance, node
			s.generation++
		}
	}
	bound := s.bound || s.settling
	p.mu.Unlock()
	return bound, nil
}

// HasBinding also treats an unreadable binding as potentially present: a database error must not reroute a Chat send to a terminal.
func (p *Port) HasBinding(a string) bool {
	bound, err := p.restore(a)
	return bound || err != nil
}

// Rewatch registers a prior write before records are read again.
func (p *Port) Rewatch(a, op string, _ time.Time) bool {
	bound, err := p.restore(a)
	if !bound && err == nil && p.Chat(a) == nil {
		return false
	}
	p.mu.Lock()
	p.state(a).ops[delivery.UUIDFor(op)] = op
	p.mu.Unlock()
	return true
}

// Watch starts at most one connection attempt or reader for this agent. A blocked runner cannot delay another agent's watch.
func (p *Port) Watch(ctx context.Context, a string) {
	p.runContext(ctx)
	p.mu.Lock()
	s := p.state(a)
	if !p.stopping && s.reading && !s.releasing && len(s.held) > 0 && len(s.active) == 0 {
		s.releasing = true
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer func() { p.mu.Lock(); s.releasing = false; p.mu.Unlock() }()
			p.release(a)
		}()
	}
	if p.stopping || s.dialing || s.reading {
		p.mu.Unlock()
		return
	}
	s.dialing = true
	p.wg.Add(1)
	p.mu.Unlock()
	go func() {
		defer p.wg.Done()
		defer func() { p.mu.Lock(); s.dialing = false; p.mu.Unlock() }()
		p.connect(ctx, a)
	}()
}

func (p *Port) connect(ctx context.Context, a string) {
	bound, err := p.restore(a)
	if err != nil || ctx.Err() != nil || !bound && p.Chat(a) == nil {
		return
	}
	r, legacy, err := p.open(ctx, a)
	if err != nil {
		p.checkEnded(ctx, a)
		return
	}
	defer r.Close()
	if ctx.Err() != nil {
		return
	}
	node := r.Node()
	if node == "" {
		node = p.Self
	}
	instance := r.Instance()
	p.mu.Lock()
	s := p.state(a)
	old, wasBound := s.instance, s.bound
	p.mu.Unlock()
	if instance != "" && wasBound && old != "" && old != instance {
		if p.settle(ctx, a) == nil {
			const modern = false
			_ = p.bind(a, node, instance, modern)
		}
		return // the next reader starts at the replacement's first unacknowledged record
	}
	if !wasBound || instance != "" && old == "" {
		if err := p.bind(a, node, instance, legacy); err != nil {
			return
		}
	} else {
		p.mu.Lock()
		s.legacy, s.proven = legacy, true
		p.mu.Unlock()
	}
	c := p.Chat(a)
	if c == nil || ctx.Err() != nil {
		return
	}
	p.mu.Lock()
	s.reading, s.reader, s.seen, s.ackedFor = true, r, 0, 0
	p.mu.Unlock()
	stopClose := context.AfterFunc(ctx, func() { _ = r.Close() })
	defer stopClose()
	if p.OnRead != nil && ctx.Err() == nil {
		p.OnRead(a)
	}
	p.release(a)
	p.read(ctx, a, c, r)
}

func (p *Port) open(ctx context.Context, a string) (*holder.Reader, bool, error) {
	if p.Open != nil {
		r, err := p.Open(ctx, p.Socket(a), 0)
		return r, err == nil && r.Instance() == "", err
	}
	return holder.Connect(ctx, p.Socket(a), 0)
}

func (p *Port) bind(a, node, instance string, legacy bool) error {
	if instance != "" && p.SaveBinding != nil {
		stored, err := json.Marshal(binding{Instance: instance, Node: node})
		if err != nil {
			return err
		}
		if err := p.SaveBinding(a, string(stored)); err != nil {
			return err
		}
	}
	p.mu.Lock()
	s := p.state(a)
	adopting := s.bound && (s.instance == instance || s.instance == "" && s.legacy)
	s.bound, s.loaded, s.instance, s.node, s.legacy, s.proven = true, true, instance, node, legacy, true
	if !adopting {
		s.generation++
		if s.launchWaiting {
			s.state, s.tasks, s.tasksKnown = "", nil, false
			s.launchWaiting = false
		}
	}
	p.mu.Unlock()
	return nil
}

func (p *Port) checkEnded(ctx context.Context, a string) {
	p.mu.Lock()
	s := p.state(a)
	bound, instance, node := s.bound, s.instance, s.node
	p.mu.Unlock()
	if !bound || instance == "" || ctx.Err() != nil {
		return
	}
	var serves bool
	var err error
	if node == "" {
		err = errors.New("the holder's device is unknown")
	} else if node == p.Self {
		serves, err = holder.ServesHere(p.Socket(a), instance)
	} else if p.Serves != nil {
		serves, err = p.Serves(a, node, instance)
	} else {
		err = errors.New("the runner cannot be asked about its holder")
	}
	if err == nil && !serves && ctx.Err() == nil {
		_ = p.settle(ctx, a)
	}
}
