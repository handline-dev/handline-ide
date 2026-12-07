package nodes

import (
	"fmt"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// channelAsk is an update channel asked of a node's Mac app (pick, "" for its build's own), named in each heartbeat answer
// (app_channel) until it ends: done is closed with err nil once a heartbeat shows the app on it, or with why it ended otherwise.
type channelAsk struct {
	pick string
	done chan struct{}
	err  error
}

// end closes a's done with err; the caller holds the registry's mu.
func (a *channelAsk) end(err error) {
	a.err = err
	close(a.done)
}

// DefaultChannelWait is how long SetAppChannel waits: a heartbeat answer hands the pick over, the shell takes it from the runner's
// file within seconds, and the next heartbeat shows it (runner.BeatEvery apart). As long as an Update waits (DefaultUpdateWait).
const DefaultChannelWait = DefaultUpdateWait

// SetAppChannel has node's Mac app use the update channel pick ("" for its build's own) and returns once a heartbeat shows the app on
// it; refused when the machine is offline, no Mac app that reads updates is open there or it closes, a later pick replaces this one,
// or none shows the pick in ChannelWait. stop (the caller hanging up) ends the wait early.
func (r *Registry) SetAppChannel(node, pick string, stop <-chan struct{}) error {
	b, _, ok := r.Heard(node)
	switch {
	case !ok || !r.Online(node):
		return rpc.Refused("it is offline", "app", "")
	case b.App == nil || b.App.Channel == "":
		return rpc.Refused(r.noApp(node), "app", "")
	}
	ask := &channelAsk{pick: pick, done: make(chan struct{})}
	r.mu.Lock()
	if was := r.chanAsks[node]; was != nil {
		was.end(rpc.Refused("a later pick of the channel replaced this one", "app", ""))
	}
	r.chanAsks[node] = ask
	r.mu.Unlock()
	wait := r.ChannelWait
	if wait <= 0 {
		wait = DefaultChannelWait
	}
	timeout := time.NewTimer(wait)
	defer timeout.Stop()
	why := fmt.Errorf("the Mac app did not take the channel in %s", wait)
	select {
	case <-ask.done:
		return ask.err
	case <-timeout.C:
	case <-stop:
		why = fmt.Errorf("the call ended before the Mac app took the channel")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-ask.done:
		return ask.err
	default:
	}
	delete(r.chanAsks, node)
	return rpc.Refused(why.Error(), "app", "")
}

// noApp is why node's Mac app takes no channel pick, naming the machine.
func (r *Registry) noApp(node string) string {
	return "no Mac app that reads updates is open on " + r.nodeName(node)
}

// appChannel is the app_channel a heartbeat answer to node names, nil for none: the pick asked, until app shows the app on it or no
// app that reads updates.
func (r *Registry) appChannel(node string, app *runner.App) *runner.AppChannel {
	r.mu.Lock()
	defer r.mu.Unlock()
	ask := r.chanAsks[node]
	switch {
	case ask == nil:
		return nil
	case app == nil || app.Channel == "":
		ask.end(rpc.Refused(r.noApp(node), "app", ""))
	case app.Channel == orOwn(ask.pick, app.Own):
		ask.end(nil)
	default:
		return &runner.AppChannel{Pick: ask.pick}
	}
	delete(r.chanAsks, node)
	return nil
}

func orOwn(pick, own string) string {
	if pick == "" {
		return own
	}
	return pick
}
