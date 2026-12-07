package runner

import (
	"errors"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/protocol/rpc"
)

// leaseWatch is how often the runner asks whether a command it holds a lease for still runs.
const leaseWatch = 2 * time.Second

// takeLease is a command's lease.take (hl use <run> -- <cmd>): the master cannot see a process here, so the runner holds the lease
// for it. It is asked as a hold, and given back once the command's process (the caller) is gone, if hl use has not given it back first.
func (r *Runner) takeLease(l *rpc.Link, c *rpc.Conn, params map[string]any) (any, error) {
	if hold, _ := params["hold"].(bool); hold {
		return r.forwardOn(l, c, "lease.take", params)
	}
	pid := c.Pid
	began, ok := peer.Started(pid)
	if pid == 0 || !ok {
		return nil, rpc.BadRequestError("a command's lease is taken over the local socket, by the process the command runs under", "hold",
			rpc.InvalidParams)
	}
	asked := make(map[string]any, len(params)+1)
	for k, v := range params {
		asked[k] = v
	}
	asked["hold"] = true
	got, err := r.forwardOn(l, c, "lease.take", asked)
	if err != nil {
		return got, err
	}
	reply, _ := got.(map[string]any)
	if id, ok := rpc.AsInt(reply["lease"]); ok {
		r.mu.Lock() // Close waits on wg once stopped is set: none is added after
		if !r.stopped {
			r.wg.Add(1)
			go r.giveBackWhenGone(c.Caller.Key, params["agent"], id, pid, began)
		}
		r.mu.Unlock()
	}
	return got, nil
}

// giveBackWhenGone gives lease id back as agent once process pid, which began at began, no longer runs.
func (r *Runner) giveBackWhenGone(agent string, name any, id int64, pid int, began time.Time) {
	defer r.wg.Done()
	t := time.NewTicker(leaseWatch)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
		}
		if now, ok := peer.Started(pid); ok && now.Equal(began) {
			continue
		}
		r.mu.Lock()
		l := r.link
		r.mu.Unlock()
		if l == nil {
			continue // given back once the master is reached again
		}
		_, err := l.Call("node.forward", map[string]any{"agent": agent, "method": "lease.release",
			"params": map[string]any{"agent": name, "lease": id}, "client": "hl"}, hlclient.DeadlineOf("lease.release"))
		var answered *rpc.Error
		if err == nil || errors.As(err, &answered) { // a refusal is the master's word: the lease is not this agent's now
			return
		}
		r.cfg.Log("runner: lease %d of %s, whose command ended, could not be given back: %v", id, agent, err)
	}
}

func (r *Runner) forwardOn(l *rpc.Link, c *rpc.Conn, name string, params map[string]any) (any, error) {
	return l.Call("node.forward", map[string]any{"agent": c.Caller.Key, "method": name, "params": params, "client": c.HelloClient(),
		"cwd": c.Cwd()}, hlclient.DeadlineOf(name))
}
