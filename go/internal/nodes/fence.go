package nodes

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// fenceWait is how long Fence waits for the calls a runner forwarded for an agent to end.
const fenceWait = 5 * time.Second

// forward is one call a runner forwarded for an agent, from before its onNode check to the end of its dispatch.
type forward struct {
	ctx    context.Context // cancelled by Fence
	cancel context.CancelFunc
	done   chan struct{}
}

// beginForward registers a forwarded call of agent, refusing it while agent is fenced; the check and the registration are one step,
// so no call passes unseen by Fence. end must run when the call is over.
func (r *Registry) beginForward(agent string) (f *forward, end func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fenced[agent] {
		return nil, nil, rpc.Refused(addr.Ref(agent)+" has no session on this runner", "not_on_node", "")
	}
	f = &forward{done: make(chan struct{})}
	f.ctx, f.cancel = context.WithCancel(context.Background())
	if r.forwarding[agent] == nil {
		r.forwarding[agent] = map[*forward]bool{}
	}
	r.forwarding[agent][f] = true
	return f, func() {
		f.cancel()
		r.mu.Lock()
		delete(r.forwarding[agent], f)
		if len(r.forwarding[agent]) == 0 {
			delete(r.forwarding, agent)
		}
		r.mu.Unlock()
		close(f.done)
	}, nil
}

// Fence keeps the runners from writing for agent until release runs: calls they forwarded for it before are cancelled and waited for, so
// none of them commits after Fence returns, and a call that comes after is refused as for a session that is not there. The move of
// agent's task holds it over its transaction. The move is a person's call, never a call the agent forwards, so it is not among the calls
// it waits for. It fails, with nothing fenced, when a call does not end within fenceWait.
func (r *Registry) Fence(agent string) (release func(), err error) {
	r.mu.Lock()
	if r.fenced[agent] {
		r.mu.Unlock()
		return nil, fmt.Errorf("%s is being moved already", addr.Ref(agent))
	}
	r.fenced[agent] = true
	var pending []*forward
	for f := range r.forwarding[agent] {
		pending = append(pending, f)
	}
	r.mu.Unlock()
	var once sync.Once
	unfence := func() {
		once.Do(func() {
			r.mu.Lock()
			delete(r.fenced, agent)
			r.mu.Unlock()
		})
	}
	wait := r.FenceWait
	if wait == 0 {
		wait = fenceWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for _, f := range pending {
		f.cancel()
	}
	for _, f := range pending {
		select {
		case <-f.done:
		case <-timer.C:
			unfence()
			return nil, fmt.Errorf("%s is still writing; try again", addr.Ref(agent))
		}
	}
	return unfence, nil
}
