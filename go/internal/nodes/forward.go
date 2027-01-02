package nodes

import (
	"context"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/protocol/rpc"
)

func forwardContext(c *rpc.Conn, hasAsk bool) (context.Context, context.CancelFunc) {
	caller := c.CallContext()
	if caller == nil {
		return context.WithCancel(context.Background()) // a call that did not ask to be canceled runs to its end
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

// forwardCall is node.forward: a runner's call for one of its agents, run on the master's local server as that agent.
func (r *Registry) forwardCall(c *rpc.Conn, p map[string]any) (any, error) {
	node := r.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.forward is a runner's own call, on its link", "node", "")
	}
	agent, _ := p["agent"].(string)
	method, _ := p["method"].(string)
	if agent == "" || method == "" {
		return nil, rpc.BadRequestError("agent and method are strings", "method", rpc.InvalidParams)
	}
	if notForwarded(method) {
		return nil, rpc.Refused(method+" is not forwarded", "method", "")
	}
	fwd, endForward, err := r.beginForward(agent) // before the check, so a Fence sees this call
	if err != nil {
		return nil, err
	}
	defer endForward()
	if err := r.onNode(agent, node); err != nil {
		return nil, err
	}
	params, _ := p["params"].(map[string]any)
	if method == "hook.record" && params["kind"] == "StopFailure" {
		if data, ok := params["data"].(map[string]any); ok {
			data["runner_login_node"] = node
		}
	}
	client, _ := p["client"].(string)
	cwd, _ := p["cwd"].(string)
	home, err := r.runnerHome(node) // before the call has any effect
	if err != nil {
		return nil, err
	}
	l := r.local()
	ctx, cancel := forwardContext(c, rpc.HasAskKey(method, params))
	defer cancel()
	defer context.AfterFunc(fwd.ctx, cancel)() // a Fence cancels the call
	if (method == "task.done" || method == "task.handoff") && params != nil {
		ctx = finishWorkContext(ctx, node, params)
		delete(params, "work")
	}
	res, err := l.DispatchContext(ctx, l.AgentCaller(agent), client, cwd, method, params)
	if err != nil {
		return res, err
	}
	return r.answerFor(node, home, res), nil
}

func finishWorkContext(ctx context.Context, node string, params map[string]any) context.Context {
	work := rpc.ForwardWork{Node: node}
	if fields, ok := params["work"].(map[string]any); ok {
		work.Branch, _ = fields["branch"].(string)
		work.SHA, _ = fields["sha"].(string)
		work.Repo, _ = fields["repo"].(string)
	}
	return rpc.WithForwardWork(ctx, work)
}
