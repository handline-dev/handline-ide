package screenpipe

import (
	"time"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// StoppedGate is the gate of the refusal an agent hears for a source its owner stopped: hl says it and does not go round it.
const StoppedGate = "stopped"

// DefaultUndo is how long a Stop can be undone; DefaultNeedWait is how long a login need's call waits for the person before it says it
// still waits.
const (
	DefaultUndo     = 10 * time.Second
	DefaultNeedWait = 5 * time.Minute
)

// callersOwn is keyOf's: the call is the agent's own, on its own source.
const callersOwn = true

// need is an agent's word that it waits for a person's login on its browser: done is closed when the person who held the page has given
// it back, or the need is ended some other way (ended says which).
type need struct {
	what  string
	tab   uint64 // the use of the web tab it waits on (Hub.TabUse), 0 for the agent's own browser
	held  bool   // a person has held the page since the need began
	calls int    // the calls waiting on it
	done  chan struct{}
	ended string // "", "done", "stopped" or "closed"
}

func (h *Hub) undoWithin() time.Duration {
	if h.Undo > 0 {
		return h.Undo
	}
	return DefaultUndo
}

func (h *Hub) needWait() time.Duration {
	if h.NeedWait > 0 {
		return h.NeedWait
	}
	return DefaultNeedWait
}

// sourceWord is what a refusal calls k's source for an agent.
func (h *Hub) sourceWord(k key) string {
	switch {
	case k.source == "sim":
		return "simulator"
	case k.source == Window:
		return "window"
	case h.tabOf(k) != "":
		return "tab"
	}
	return "browser"
}

// stoppedErr is the refusal of an agent's use of a source its owner stopped, nil when it is not; under mu.
func (h *Hub) stoppedLocked(k key) error {
	if _, ok := h.stops[k]; !ok {
		return nil
	}
	return rpc.Refused("the owner stopped your use of this "+h.sourceWord(k), StoppedGate, "")
}

// Stopped reports whether the owner stopped the agent's use of its browser: its web tab calls are refused then.
func (h *Hub) Stopped(agent string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.init()
	_, ok := h.stops[key{agent, "browser"}]
	return ok
}

// Reopened is an agent that opened a new page of its own after a stop: it may use it, and the stop ends.
func (h *Hub) Reopened(agent string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.init()
	_, was := h.stops[key{agent, "browser"}]
	delete(h.stops, key{agent, "browser"})
	h.mu.Unlock()
	if was {
		h.announceStop(key{agent, "browser"}, nil)
	}
}

// Unstop ends every stop of the agent's sources, as its next task starts.
func (h *Hub) Unstop(agent string) {
	if h == nil {
		return
	}
	for _, s := range append(append([]string{}, Sources...), Window) {
		k := key{agent, s}
		h.mu.Lock()
		h.init()
		_, was := h.stops[k]
		delete(h.stops, k)
		h.mu.Unlock()
		if was {
			h.announceStop(k, nil)
		}
	}
}

// announceStop tells watchers of k, and the agent's view, that its stop began (at) or ended (nil).
func (h *Hub) announceStop(k key, at *time.Time) {
	var shown any
	if at != nil {
		shown = at.UTC().Format("2006-01-02T15:04:05Z")
	}
	notice := watchNotice{"screen_stopped", map[string]any{"source": k.source, "stopped": shown}}
	if to := h.stage(k, notice); len(to) > 0 {
		h.inOrder(k, func() { notify(to, notice) })
	}
	h.changed(k.agent)
}

// stopCall is screen.stop: the owner stops an agent's use of a source, or undoes it within a few seconds. One place decides it for every
// source: the agent's screen.act on it is refused until the undo or its next task, and a login it waited for is over. The app's web tab
// stays open and becomes the person's.
func (h *Hub) stopCall(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := namedKey(c, params)
	if err != nil {
		return nil, err
	}
	if undo, _ := params["undo"].(bool); undo {
		return h.undoStop(k)
	}
	h.mu.Lock()
	h.init()
	if !h.hasLocked(k) {
		h.mu.Unlock()
		return nil, noSource(k)
	}
	now := h.now()
	if _, ok := h.stops[k]; !ok {
		h.stops[k] = now
	}
	at := h.stops[k]
	h.mu.Unlock()
	h.endNeedOf(k, "stopped")
	if k.source == "browser" && h.StopTab != nil {
		h.StopTab(k.agent)
	}
	h.announceStop(k, &at)
	return map[string]any{"accepted": true, "said": addr.Ref(k.agent) + "'s use of its " + h.sourceWord(k) + " is stopped"}, nil
}

func (h *Hub) undoStop(k key) (any, error) {
	h.mu.Lock()
	h.init()
	at, ok := h.stops[k]
	switch {
	case !ok:
		h.mu.Unlock()
		return nil, rpc.Refused("nothing is stopped there", "state", "")
	case h.now().After(at.Add(h.undoWithin())):
		h.mu.Unlock()
		return nil, rpc.Refused("too late to undo the stop", "state", "")
	}
	delete(h.stops, k)
	h.mu.Unlock()
	if k.source == "browser" && h.UnstopTab != nil {
		h.UnstopTab(k.agent)
	}
	h.announceStop(k, nil)
	return map[string]any{"accepted": true, "said": addr.Ref(k.agent) + " has its " + h.sourceWord(k) + " back"}, nil
}

// hasLocked reports whether k is a source of the agent now: its own runs, it drives a web tab, or it captured a window; under mu.
func (h *Hub) hasLocked(k key) bool {
	switch {
	case k.source == Window:
		return h.windows[k.agent] != nil
	case h.open[k]:
		return true
	}
	return k.source == "browser" && h.WebTab != nil && h.WebTab(k.agent) != ""
}

// endNeedOf ends k's login need, if any, for reason, and tells watchers and the view it is over.
func (h *Hub) endNeedOf(k key, reason string) {
	h.mu.Lock()
	n := h.needs[k]
	if n != nil {
		endNeed(h, k, n, reason)
		h.announceNeedLocked(k, "", "")
	}
	h.mu.Unlock()
}

// TabGone ends a login wait when the browser in use changed. Late news leaves a wait on the current browser alone.
func (h *Hub) TabGone(agent string) {
	if h == nil {
		return
	}
	k := key{agent, "browser"}
	h.mu.Lock()
	n := h.needs[k]
	if n != nil && n.tab != h.tabUse(agent) {
		endNeed(h, k, n, "closed")
		h.announceNeedLocked(k, "", "")
	}
	h.mu.Unlock()
}

// TabMoved is an agent whose page a person took to another tab: a login it waits for on a tab goes with the page, and the hold that counts
// is one of the page where it is now. A wait on its own browser stays one: a move that fails leaves that browser.
func (h *Hub) TabMoved(agent string) {
	if h == nil {
		return
	}
	k := key{agent, "browser"}
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := h.needs[k]; n != nil && n.tab != 0 {
		n.tab, n.held = h.tabUse(agent), false
	}
}

// hungUp is a call that waited on n ending: n ends with the last of them, and no other need does, as one may have taken its place.
func (h *Hub) hungUp(k key, n *need) {
	h.mu.Lock()
	n.calls--
	if n.calls <= 0 && n.ended == "" {
		endNeed(h, k, n, "gone")
		h.announceNeedLocked(k, "", "")
	}
	h.mu.Unlock()
}

// endNeed ends need n of k for reason, under mu: the call that waits on it is answered.
func endNeed(h *Hub, k key, n *need, reason string) {
	if n.ended != "" {
		return
	}
	n.ended = reason
	close(n.done)
	delete(h.needs, k)
}

// needCall is screen.need, an agent's word that it waits for the person's login on its browser. It marks the source as needing it, shown
// to watchers and on the agent's view, and waits until a person who held the page has given it back: then it clears the mark and answers
// done. A wait past NeedWait answers still waiting and keeps the mark, so the agent can call again. A stop or a close ends it.
func (h *Hub) needCall(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := keyOf(c, params, callersOwn)
	if err != nil {
		return nil, err
	}
	what, _ := params["for"].(string)
	if len(what) > 200 {
		what = what[:200]
	}
	h.mu.Lock()
	h.init()
	if err := h.stoppedLocked(k); err != nil {
		h.mu.Unlock()
		return nil, err
	}
	// One read says both that the agent drives a web tab and which: the tabs change while mu is held.
	var tab uint64
	var has bool
	if k.source == "browser" && h.TabUse != nil {
		tab = h.TabUse(k.agent)
		has = tab != 0 || h.open[k]
	} else {
		has = h.hasLocked(k)
	}
	if !has {
		h.mu.Unlock()
		return nil, noSource(k)
	}
	n := h.needs[k]
	if n != nil && n.tab != tab { // it waited on a use of a page that is over
		endNeed(h, k, n, "closed")
		n = nil
	}
	fresh := n == nil
	if fresh {
		n = &need{tab: tab, done: make(chan struct{})}
		h.needs[k] = n
	}
	n.what = what
	n.calls++
	n.held = n.held || h.needHeldLocked(k, n)
	if fresh {
		h.announceNeedLocked(k, "login", what)
	}
	h.mu.Unlock()
	h.settleNeed(k)
	timer := time.NewTimer(h.needWait())
	defer timer.Stop()
	select {
	case <-n.done:
	case <-timer.C:
		h.mu.Lock()
		n.calls--
		h.mu.Unlock()
		return map[string]any{"accepted": true, "done": false, "said": "still waiting for the person: call again to keep waiting"}, nil
	case <-c.Done():
		h.hungUp(k, n) // nobody waits for the person now
		return nil, rpc.Refused("the call ended", "state", "")
	}
	h.mu.Lock()
	reason := n.ended
	h.mu.Unlock()
	switch reason {
	case "stopped":
		return nil, rpc.Refused("the owner stopped your use of this "+h.sourceWord(k), StoppedGate, "")
	case "closed":
		return nil, rpc.Refused("the "+h.sourceWord(k)+" was closed", "state", "")
	}
	return map[string]any{"accepted": true, "done": true, "said": "the person is done: go on"}, nil
}

// announceNeedLocked tells watchers of k, and the view, what the agent waits for ("" when it no longer does). It is called under the hold
// of mu that changed the need, so the notices are queued in the order of the changes.
func (h *Hub) announceNeedLocked(k key, kind, what string) {
	told := map[string]any{"source": k.source, "needs": nil}
	if kind != "" {
		told["needs"], told["for"] = kind, what
	}
	notice := watchNotice{"screen_needs", told}
	if to := h.stageLocked(k, notice); len(to) > 0 {
		h.inOrder(k, func() { notify(to, notice) })
	}
	h.changed(k.agent)
}

func (h *Hub) needHeldLocked(k key, n *need) bool {
	if k.source == "browser" && n.tab != 0 {
		hd := h.holds[webTab(k.agent)]
		return hd != nil && hd.tabUse == n.tab
	}
	return h.holds[k] != nil
}

// settleNeed is a hold of k that changed: the first one a login need sees marks that a person came, and the end of it ends the need.
// A web tab's hold is the browser's.
func (h *Hub) settleNeed(k key) {
	if k.source == "webtab" {
		k.source = "browser"
	}
	h.mu.Lock()
	n := h.needs[k]
	if n == nil {
		h.mu.Unlock()
		return
	}
	if k.source == "browser" && n.tab != h.tabUse(k.agent) {
		endNeed(h, k, n, "closed")
		h.announceNeedLocked(k, "", "")
		h.mu.Unlock()
		return
	}
	if h.needHeldLocked(k, n) {
		n.held = true
		h.mu.Unlock()
		return
	}
	done := n.held
	if done {
		endNeed(h, k, n, "done")
		h.announceNeedLocked(k, "", "")
	}
	h.mu.Unlock()
}
