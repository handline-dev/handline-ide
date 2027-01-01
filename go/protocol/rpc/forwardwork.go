package rpc

import "context"

// ForwardWork is the worktree state supplied by the runner on its authenticated link.
type ForwardWork struct{ Node, Branch, SHA, Repo string }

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
