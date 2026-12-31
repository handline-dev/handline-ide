package rpc

import "context"

// ForwardWork is the worktree state supplied by the runner on its authenticated link.
type ForwardWork struct{ Node, Branch, SHA string }

type forwardWorkKey struct{}

func WithForwardWork(ctx context.Context, work ForwardWork) context.Context {
	return context.WithValue(ctx, forwardWorkKey{}, work)
}

func (c *Conn) ForwardWork() (ForwardWork, bool) {
	if c.CallContext() == nil {
		return ForwardWork{}, false
	}
	work, ok := c.CallContext().Value(forwardWorkKey{}).(ForwardWork)
	return work, ok
}

type stampsStartsKey struct{}

// WithStampsStarts marks a call forwarded by a runner that stamps its work reports with the task start it was told of.
func WithStampsStarts(ctx context.Context) context.Context {
	return context.WithValue(ctx, stampsStartsKey{}, true)
}

// StampsStarts is whether the call came from such a runner.
func (c *Conn) StampsStarts() bool {
	if c.CallContext() == nil {
		return false
	}
	stamps, _ := c.CallContext().Value(stampsStartsKey{}).(bool)
	return stamps
}
