package runner

import (
	"errors"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// ForwardCancelCapability is set in a master's hello on a runner link. Runners from v0.1.903 give a forwarded call a deadline without it;
// later ones do not read it.
const ForwardCancelCapability = "forward_cancel"

// wakeForwarders tells waiting asks that a replacement link is available. The caller holds mu.
func (r *Runner) wakeForwarders() {
	if r.linkReady != nil {
		close(r.linkReady)
		r.linkReady = nil
	}
}

func (r *Runner) forwardOn(link *rpc.Link, c *rpc.Conn, name string, params map[string]any, settle time.Duration) (any, error) {
	request := map[string]any{"agent": c.Caller.Key, "method": name, "params": params, "client": c.HelloClient(), "cwd": c.Cwd()}
	hasAsk := rpc.HasAskKey(name, params)
	for {
		result, err := link.CallUntil("node.forward", request, c.Done(), settle)
		if !hasAsk || !errors.Is(err, rpc.ErrHungUp) {
			return result, err
		}
		link = r.nextLink(link, c.Done())
		if link == nil {
			return nil, err
		}
	}
}

func (r *Runner) nextLink(previous *rpc.Link, callerDone <-chan struct{}) *rpc.Link {
	for {
		select {
		case <-callerDone:
			return nil
		case <-r.stop:
			return nil
		default:
		}
		r.mu.Lock()
		if r.link != nil && r.link != previous {
			link := r.link
			r.mu.Unlock()
			return link
		}
		if r.linkReady == nil {
			r.linkReady = make(chan struct{})
		}
		ready := r.linkReady
		r.mu.Unlock()
		select {
		case <-callerDone:
			return nil
		case <-r.stop:
			return nil
		case <-ready:
		}
	}
}
