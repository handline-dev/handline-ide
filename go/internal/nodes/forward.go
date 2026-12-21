package nodes

import (
	"context"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/protocol/rpc"
)

func forwardContext(c *rpc.Conn, hasAsk bool) (context.Context, context.CancelFunc) {
	caller := c.CallContext()
	if caller == nil {
		return context.WithCancel(context.Background()) // older runners do not retry a lost call
	}
	return untilLinkEnds(caller, c.Done(), hasAsk)
}

func untilLinkEnds(caller context.Context, linkDone <-chan struct{}, hasAsk bool) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(caller)
	go func() {
		select {
		case <-linkDone:
			if hasAsk {
				cancel(agent.ErrAskHeld)
			} else {
				cancel(context.Canceled)
			}
		case <-ctx.Done():
		}
	}()
	return ctx, func() { cancel(context.Canceled) }
}
