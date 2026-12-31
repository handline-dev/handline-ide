package runner

import (
	"cmp"
	"errors"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/protocol/rpc"
)

// ForwardCancelCapability is set in hello on a runner link that supports cancellation and ask recovery.
const ForwardCancelCapability = "forward_cancel"

// wakeForwarders tells waiting asks that a replacement link is available. The caller holds mu.
func (r *Runner) wakeForwarders() {
	if r.linkReady != nil {
		close(r.linkReady)
		r.linkReady = nil
	}
}

func (r *Runner) forwardOn(link *rpc.Link, cancelable bool, c *rpc.Conn, name string, params map[string]any, settle time.Duration) (any, error) {
	request := map[string]any{"agent": c.Caller.Key, "method": name, "params": params, "client": c.HelloClient(), "cwd": c.Cwd(), "wire": Wire}
	hasAsk := rpc.HasAskKey(name, params)
	for {
		if !cancelable {
			return link.Call("node.forward", request, cmp.Or(r.cfg.Waits.Forward, hlclient.DeadlineOf(name)))
		}
		result, err := link.CallUntil("node.forward", request, c.Done(), settle)
		if !hasAsk || !errors.Is(err, rpc.ErrHungUp) {
			return result, err
		}
		link, cancelable = r.nextLink(link, c.Done())
		if link == nil {
			return nil, err
		}
	}
}

func (r *Runner) nextLink(previous *rpc.Link, callerDone <-chan struct{}) (*rpc.Link, bool) {
	for {
		select {
		case <-callerDone:
			return nil, false
		case <-r.stop:
			return nil, false
		default:
		}
		r.mu.Lock()
		if r.link != nil && r.link != previous {
			link, cancelable := r.link, r.forwardCancel
			r.mu.Unlock()
			return link, cancelable
		}
		if r.linkReady == nil {
			r.linkReady = make(chan struct{})
		}
		ready := r.linkReady
		r.mu.Unlock()
		select {
		case <-callerDone:
			return nil, false
		case <-r.stop:
			return nil, false
		case <-ready:
		}
	}
}
