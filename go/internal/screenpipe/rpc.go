package screenpipe

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// Register adds screen.attach, detach, input, take, release, close, act and status.
func (h *Hub) Register(s *rpc.Server) {
	s.Register("screen.attach", rpc.Method{Session: true, Verbatim: true, Handler: h.attach})
	s.Register("screen.detach", rpc.Method{Session: true, Handler: h.detach})
	s.Register("screen.input", rpc.Method{Session: true, Unkept: true, Handler: h.input})
	s.Register("screen.take", rpc.Method{Session: true, Handler: h.take})
	s.Register("screen.release", rpc.Method{Session: true, Handler: h.releaseCall})
	s.Register("screen.close", rpc.Method{Session: true, Handler: h.closeCall})
	s.Register("screen.stop", rpc.Method{Session: true, Handler: h.stopCall})
	s.Register("screen.need", rpc.Method{Waits: true, Handler: h.needCall})
	s.Register("screen.act", rpc.Method{Handler: h.act})
	s.Register("screen.status", rpc.Method{Read: true, Handler: h.status})
}

func noSource(k key) error {
	err := rpc.NotFoundError(addr.Ref(k.agent) + " has no " + k.source + " open")
	err.Data = map[string]any{"what": "source", "name": k.source}
	return err
}

// keyOf is the agent and source a call names; an agent's own call names only the source.
func keyOf(c *rpc.Conn, params map[string]any, own bool) (key, error) {
	source, _ := params["source"].(string)
	if !slices.Contains(Sources, source) && source != Window {
		return key{}, rpc.BadParam(fmt.Sprintf("source is one of %v or %s", Sources, Window), "source")
	}
	if own {
		if c.Caller.Kind != "agent" {
			return key{}, rpc.Refused("this is an agent's own call, on its own source", "role", "")
		}
		return key{c.Caller.Key, source}, nil
	}
	agent, _ := params["agent"].(string)
	if agent == "" {
		return key{}, rpc.BadParam("agent is a name", "agent")
	}
	return key{agent, source}, nil
}

// HolderName is the name a hold taken on c is kept under.
func HolderName(c *rpc.Conn) string {
	n, _ := c.Caller.Info["name"].(string)
	return n
}

func callerKind(c *rpc.Conn) string {
	if c.Caller.Kind == "device" {
		return "device"
	}
	return "person"
}

func (h *Hub) attach(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := keyOf(c, params, false)
	if err != nil {
		return nil, err
	}
	as := rpc.AskedAgent(params)
	ch, err := h.join(c, k, as)
	if errors.Is(err, ErrNotOpen) {
		return nil, noSource(k)
	}
	if err != nil {
		return nil, rpc.Refused(addr.Ref(k.agent)+"'s "+k.source+" could not be watched: "+err.Error(), "state", "")
	}
	select {
	case <-ch.first:
	case <-timeAfter(frameWithin):
	}
	ch.mu.Lock()
	seq, last := ch.seq, ch.last
	ch.mu.Unlock()
	var frame any
	if last != nil {
		frame = map[string]any{"data": base64.StdEncoding.EncodeToString(last.JPEG), "width": last.Width, "height": last.Height}
	}
	ch.mu.Lock()
	stopped := ch.stopped
	ch.mu.Unlock()
	if stopped { // it ended while the first frame was awaited
		return nil, noSource(k)
	}
	c.AfterReply(func() { ch.activate(c, seq) })
	h.mu.Lock()
	inUse := h.inUseLocked(k)
	h.mu.Unlock()
	return map[string]any{"agent": as, "source": k.source, "seq": seq, "frame": frame, "holder": h.holder(k), "in_use": inUse}, nil
}

func (h *Hub) hangUp(c *rpc.Conn) {
	h.mu.Lock()
	keys := h.conns[c]
	delete(h.conns, c)
	h.mu.Unlock()
	for k := range keys {
		h.leave(c, k)
	}
}

func (h *Hub) detach(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := keyOf(c, params, false)
	if err != nil {
		return nil, err
	}
	h.leave(c, k)
	return map[string]any{}, nil
}

// watching is k's channel when c watches it, nil otherwise.
func (h *Hub) watching(c *rpc.Conn, k key) *channel {
	h.mu.Lock()
	h.init()
	ch := h.chans[k]
	h.mu.Unlock()
	if ch == nil {
		return nil
	}
	ch.mu.Lock()
	defer ch.mu.Unlock()
	if ch.watchers[c] == nil {
		return nil
	}
	return ch
}

func (h *Hub) input(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := keyOf(c, params, false)
	if err != nil {
		return nil, err
	}
	ev, err := ParseInput(params["event"])
	if err != nil {
		return nil, err
	}
	if ev.OnDevice() && k.source != "sim" {
		return nil, rpc.BadParam("a "+pageWord(k.source)+" has no buttons to press or turn", "event")
	}
	if ev.Kind == "nav" && k.source != "browser" {
		return nil, rpc.Refused("a "+pageWord(k.source)+" has no address to move", "unsupported", "")
	}
	h.mu.Lock()
	h.init()
	hd := h.holds[h.holdKey(k)]
	if hd != nil && hd.name == HolderName(c) {
		hd.last = h.now()
	}
	h.mu.Unlock()
	switch {
	case hd == nil:
		return nil, rpc.Refused(addr.Ref(k.agent)+" has the "+pageWord(k.source)+": take it first", "input_holder", "")
	case hd.name != HolderName(c):
		return nil, rpc.Refused(addr.Ref(hd.name)+" has the "+pageWord(k.source), "input_holder", "")
	}
	ch := h.watching(c, k)
	if ch == nil {
		return nil, rpc.Refused("attach the "+k.source+" first", "state", "")
	}
	ch.mu.Lock()
	src := ch.src
	ch.mu.Unlock()
	if err := src.Input(ev); err != nil {
		return nil, rpc.Refused("the input did not reach "+addr.Ref(k.agent)+"'s "+k.source+": "+err.Error(), "state", "")
	}
	return map[string]any{"accepted": true, "said": "sent"}, nil
}

// pageWord is what a refusal calls the source.
func pageWord(source string) string {
	switch source {
	case "browser", "webtab":
		return "page"
	case "sim":
		return "device"
	}
	return source
}

func (h *Hub) take(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := keyOf(c, params, false)
	if err != nil {
		return nil, err
	}
	force, _ := params["force"].(bool)
	view, err := ViewOf(params)
	if err != nil {
		return nil, err
	}
	if h.watching(c, k) == nil {
		return nil, rpc.Refused("attach the "+k.source+" first", "state", "")
	}
	name := HolderName(c)
	idle := h.idleFor(k.agent)
	h.mu.Lock()
	hk := h.holdKey(k) // under mu: a tab let go of meanwhile ends this hold after it (Unhold), never before
	hd := h.holds[hk]
	use := uint64(0)
	if hk.source == "webtab" {
		use = h.tabUse(k.agent)
	}
	mineAlready := hd != nil && hd.name == name
	forced := false // another's hold is taken over
	switch {
	case mineAlready && hd.tabUse == use: // one of a tab the agent left is taken anew, which its late end leaves alone
		mine := h.againLocked(hk, hd)
		if hk.source == "webtab" && view != nil && (mine.view == nil || *mine.view != *view) { // the holder's screen turned
			mine.view = view
		}
	case hd != nil && !mineAlready && !force:
		h.mu.Unlock()
		return nil, rpc.Refused(addr.Ref(hd.name)+" has the "+pageWord(k.source), "input_holder", "")
	default:
		forced = hd != nil && !mineAlready
		refused := hd != nil && hd.refused
		if hd != nil && hd.stopIdle != nil {
			hd.stopIdle()
		}
		now := h.now()
		mine := &hold{kind: callerKind(c), name: name, person: c.Caller.Key, since: now, refused: refused, watched: true, last: now, tabUse: use}
		if hk.source == "webtab" { // another source does not resize
			mine.view = view
		}
		h.holds[hk] = mine
		h.idleLocked(hk, k, mine, idle)
	}
	h.mu.Unlock()
	if k.source == Window && h.Revoke != nil {
		h.Revoke(k.agent) // the person has the window: the agent's control of it ends at once, and is asked for again
	}
	if forced && k.source == "sim" { // the touch the last holder has down is let go; a page keeps what was typed for the new one
		h.mu.Lock()
		ch := h.chans[k]
		h.mu.Unlock()
		if err := h.release(k, ch, notTab); err != nil {
			h.logf("screen: %s's device stays pressed after %s took it: %v", k.agent, name, err)
		}
	}
	h.holderChanged(hk)
	return map[string]any{"accepted": true, "said": "you have " + addr.Ref(k.agent) + "'s " + pageWord(k.source), "holder": h.holder(k)}, nil
}

// releaseCall is screen.release: the caller's hold of the source ends once what they typed into its password fields is cleared. A
// browser's hold is looked for where holdKey keeps it now, then where it was kept before the agent moved to or from the web tab.
func (h *Hub) releaseCall(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := keyOf(c, params, namedAgent)
	if err != nil {
		return nil, err
	}
	name := HolderName(c)
	h.mu.Lock()
	h.init()
	keys := []key{h.holdKey(k), k}
	if k.source == "browser" {
		keys = append(keys, webTab(k.agent))
	}
	var hk key
	var hd, other *hold
	for _, at := range keys {
		if x := h.holds[at]; x != nil && x.name == name && hd == nil {
			hk, hd = at, x
		} else if x != nil && other == nil {
			other = x
		}
	}
	ch := h.chans[k]
	h.mu.Unlock()
	switch {
	case hd == nil && other != nil:
		return nil, rpc.Refused(other.name+" has the "+pageWord(k.source), "input_holder", "")
	case hd != nil:
		if err := h.giveBackOf(hk, hd, func() error { return h.release(k, ch, hk != k) }); err != nil {
			return nil, rpc.Refused(err.Error(), "state", "")
		}
	}
	holder := h.holder(k)
	said := addr.Ref(k.agent) + " has its " + pageWord(k.source) + " back"
	if holder["kind"] != "agent" {
		said = addr.Ref(holder["name"].(string)) + " has the " + pageWord(k.source)
	}
	return map[string]any{"accepted": true, "said": said, "holder": holder}, nil
}

// Kinds is what an agent does with a source (screen.act): the acting ones are shown to watchers, the reading ones only checked.
var (
	acting = []string{"open", "click", "type", "press", "hover", "drag", "select", "scroll", "back", "forward", "reload", "tab",
		"viewport", "upload", "download", "dialog", "eval", "close", "tap", "swipe", "button", "rotate", "launch", "install", "openurl", "stop", "uninstall"}
	reading = []string{"read", "wait", "console", "network", "shot"}
	// boxed are each source's kinds whose target has a box: the call before it is known only checks the hold, and the one with it is
	// shown.
	boxed = map[string][]string{"browser": {"click", "type", "hover", "drag", "select", "scroll", "download"}, "sim": {"tap"}}
)

// act is the agent about to use its source: refused while a person holds it, else marked in use and, when it acts, shown to watchers.
func (h *Hub) act(c *rpc.Conn, params map[string]any) (any, error) {
	k, err := keyOf(c, params, true)
	if err != nil {
		return nil, err
	}
	kind, _ := params["kind"].(string)
	if !slices.Contains(acting, kind) && !slices.Contains(reading, kind) {
		return nil, rpc.BadParam(fmt.Sprintf("kind is one of %v or %v", acting, reading), "kind")
	}
	box, err := boxParam(params["box"])
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.init()
	if kind == "open" && k.source == "browser" && h.tabOf(k) == "" { // a new page of its own is the agent's to use
		delete(h.stops, k)
	}
	if err := h.stoppedLocked(k); err != nil {
		h.mu.Unlock()
		return nil, err
	}
	held := h.heldLocked(k)
	for _, hd := range held {
		hd.refused = true
	}
	h.mu.Unlock()
	if len(held) > 0 {
		return nil, rpc.Refused(held[0].name+" has the "+pageWord(k.source), "input_holder", "")
	}
	switch {
	case kind == "close":
		h.closed(k)
	case h.tabOf(k) != "" || kind == "tab": // the web tab is no own page, and a tab list opens none
		h.use(k)
	default:
		h.opened(k)
		h.use(k)
	}
	go h.Refresh(k.agent, k.source)
	if h.Look != nil && k.source == "browser" && (box != nil || !slices.Contains(boxed[k.source], kind)) {
		h.Look(k.agent, kind, box)
	}
	if slices.Contains(acting, kind) && (box != nil || !slices.Contains(boxed[k.source], kind)) {
		h.showAct(k, kind, box)
	}
	return map[string]any{"accepted": true, "said": "go on"}, nil
}

// showAct tells k's watchers of an act of the agent, with its target's box or nil for the whole source.
func (h *Hub) showAct(k key, kind string, box any) {
	notice := watchNotice{"screen_action", map[string]any{"source": k.source, "act": kind, "box": box,
		"at": h.now().UTC().Format("2006-01-02T15:04:05Z")}}
	if to := h.stage(k, notice); len(to) > 0 {
		h.inOrder(k, func() { notify(to, notice) })
	}
}

// Acted is an act of an agent's control of a native window (hl screen click, type, key, scroll), with its target's box in the window's
// picture pixels or nil: the window is in use, and its watchers see the act as they see a browser's.
func (h *Hub) Acted(agent, kind string, box map[string]any) {
	if h == nil {
		return
	}
	k := key{agent, Window}
	h.use(k)
	if box == nil { // a nil map must not become a box that is not nil
		h.showAct(k, kind, nil)
		return
	}
	h.showAct(k, kind, box)
}

func boxParam(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, rpc.BadParam("box is {x, y, width, height}", "box")
	}
	out := map[string]any{}
	for _, f := range []string{"x", "y", "width", "height"} {
		n, ok := num(m[f])
		if !ok {
			return nil, rpc.BadParam("box is {x, y, width, height}", "box")
		}
		out[f] = n
	}
	return out, nil
}
