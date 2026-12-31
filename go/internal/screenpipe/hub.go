package screenpipe

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// DefaultInUse is how long a source counts as in use after the agent's last action on it.
const DefaultInUse = 20 * time.Second

// Hub is every source watched or held through this daemon. A hold is kept in memory: a daemon that starts again holds nothing, and the
// person takes it again.
type Hub struct {
	// Open is this machine's sources.
	Open Opener
	// Node is the runner agent runs on, "" for this machine; nil is this machine for everyone.
	Node func(agent string) string
	// NodeName is a runner's name as its owner sees it; nil names it by its id.
	NodeName func(node string) string
	// Stream and Call reach a runner's sources over its link; nil: there are no runners.
	Stream Stream
	Call   Call
	// Changed is told an agent whose open sources or their use changed, so its view follows; nil tells no one.
	Changed func(agent string)
	// Tell sends the agent one line; nil sends none.
	Tell func(agent, text string)
	// Log is told what went wrong off any caller; nil logs nothing.
	Log func(format string, args ...any)
	// WebTab is the app's web tab an agent drives as its browser, "" for its own browser; nil: none does.
	WebTab func(agent string) string
	// TabUse numbers the agent's present use of a web tab, another for each tab it is given, 0 for none: a hold of the tab is of one
	// use. nil numbers none.
	TabUse func(agent string) uint64
	// WebTabOn is the name of the machine whose app holds the web tab an agent drives, "" for none known.
	WebTabOn func(agent string) string
	// Shut shuts down this machine's sources (screen.close); nil has nothing to shut down.
	Shut Shutter
	// Own is this machine's sources without the web tab an agent drives, where a hold taken in a watch is cleared; nil is Open.
	Own Opener
	// TabHolder is told who holds the agent's web tab now, "" when nobody does: the app shows the same holder and pauses the page; nil
	// tells no one.
	TabHolder func(agent, name string, view *View)
	// Look is told each act on a web tab's page, the reading kinds too, with the target's box or nil for the whole page; nil tells no one.
	Look func(agent, kind string, box any)
	// Revoke ends an agent's control of the native window a person took over (hl screen); nil ends none.
	Revoke func(agent string)
	// About is what the agent's source shows, as AgentView.screens names it: a browser's url and title, a device's platform, device,
	// udid and app. It is asked off the hub's lock, each time a view is worked out, so it answers from memory; nil adds nothing.
	About func(agent, source string) map[string]any
	// IdleGiveBack is how long a person's hold taken in a watch lasts with no input from them before it goes back to the agent, 0 for
	// never; it is asked off the hub's lock when the hold is taken and when that time has passed. nil is DefaultIdleGiveBack for every
	// agent.
	IdleGiveBack func(agent string) time.Duration
	// GaveBack is told the person whose hold of the agent's page (its browser or its web tab) ended, off the caller; nil tells no one.
	GaveBack func(agent, name string)
	// StopTab and UnstopTab are told the owner stopped the agent's use of its web tab, and took the stop back: the tab stays open and
	// becomes the person's, or the agent has it again. nil tell no one.
	StopTab, UnstopTab func(agent string)
	// Undo is how long a stop can be undone, 0 is DefaultUndo; NeedWait is how long a login need's call waits, 0 is DefaultNeedWait.
	Undo, NeedWait time.Duration
	// InUse is how long a source is in use after an agent's action; 0 is DefaultInUse.
	InUse time.Duration
	// Now and After are the clock: After runs f once d has passed, and gives back what stops it. nil is the real one.
	Now   func() time.Time
	After func(d time.Duration, f func()) (stop func())

	mu      sync.Mutex
	chans   map[key]*channel
	holds   map[key]*hold
	used    map[key]time.Time
	open    map[key]bool           // a source of the agent's own that runs; the app's web tab it drives is WebTab's, never here
	told    map[key]map[string]any // what About said each source showed when the view was last worked out
	windows map[string]*window
	timers  map[key]func()
	stops   map[key]time.Time // the sources whose use by their agent the owner stopped, and when
	needs   map[key]*need     // the browsers whose agent waits for a person's login
	conns   map[*rpc.Conn]map[key]bool

	// looked is called between a leaving watcher's look at a hold and its give-back; only tests set it.
	looked func()

	// tabMu keeps TabHolder's calls in the order of the holds they tell.
	tabMu sync.Mutex

	// sends is each page's action notices not yet sent, in the order its actions came; one goroutine a page sends them while any wait.
	sendMu sync.Mutex
	sends  map[key]*sendQueue
}

type sendQueue struct {
	waiting []func()
}

// maxWaiting is how many of a page's notices wait for a watcher that is slow to read: past it the oldest is dropped.
const maxWaiting = 256

// inOrder runs send off the caller, after every send given before it for the same page k: a slow watcher holds no action back, none
// overtakes another, and one page's slow watcher delays no other page's notices.
func (h *Hub) inOrder(k key, send func()) {
	h.sendMu.Lock()
	if h.sends == nil {
		h.sends = map[key]*sendQueue{}
	}
	q, running := h.sends[k]
	if !running {
		q = &sendQueue{}
		h.sends[k] = q
	}
	if len(q.waiting) == maxWaiting {
		q.waiting[0] = nil
		q.waiting = q.waiting[1:]
	}
	q.waiting = append(q.waiting, send)
	h.sendMu.Unlock()
	if running {
		return
	}
	go func() {
		for {
			h.sendMu.Lock()
			if len(q.waiting) == 0 {
				delete(h.sends, k)
				h.sendMu.Unlock()
				return
			}
			next := q.waiting[0]
			q.waiting[0] = nil
			q.waiting = q.waiting[1:]
			h.sendMu.Unlock()
			next()
		}
	}()
}

type key struct{ agent, source string }

// hold is who took a source; refused is whether the agent was turned away while they held it, watched whether it was taken in a watch,
// which its holder's leaving gives back. person is who took it, "" when only their name is known; last is their latest input, and
// stopIdle stops the wait that gives it back once they stop.
type hold struct {
	view       *View // the holder's view, set for a web tab taken with one
	kind, name string
	person     string
	since      time.Time
	refused    bool
	watched    bool
	last       time.Time
	stopIdle   func()
	tabUse     uint64 // TabUse of a web tab's hold when it was taken
	first      *hold  // the hold its idle wait was made for, which the holder's further takes of it keep
}

func (h *Hub) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h *Hub) after(d time.Duration, f func()) func() {
	if h.After != nil {
		return h.After(d, f)
	}
	t := time.AfterFunc(d, f)
	return func() { t.Stop() }
}

func (h *Hub) inUse() time.Duration {
	if h.InUse > 0 {
		return h.InUse
	}
	return DefaultInUse
}

func (h *Hub) init() {
	if h.chans == nil {
		h.chans, h.holds, h.used, h.open = map[key]*channel{}, map[key]*hold{}, map[key]time.Time{}, map[key]bool{}
		h.timers, h.conns = map[key]func(){}, map[*rpc.Conn]map[key]bool{}
		h.told, h.windows = map[key]map[string]any{}, map[string]*window{}
		h.stops, h.needs = map[key]time.Time{}, map[key]*need{}
	}
}

// webTab is the key of a hold of the app's web tab an agent drives: apart from its own browser's, so neither's end ends the other.
func webTab(agent string) key { return key{agent, "webtab"} }

// holdKey is where a hold of k is kept: an agent's browser that is the app's web tab is held as the tab, as the person's click there
// holds it, so one holder is shown everywhere and either's Continue ends it.
func (h *Hub) holdKey(k key) key {
	if h.tabOf(k) != "" {
		return webTab(k.agent)
	}
	return k
}

// heldLocked is the holds that keep an agent off k: its own, and for a browser the web tab's, under h.mu.
func (h *Hub) heldLocked(k key) []*hold {
	var out []*hold
	if hd := h.holds[k]; hd != nil {
		out = append(out, hd)
	}
	if k.source == "browser" {
		if hd := h.holds[webTab(k.agent)]; hd != nil {
			out = append(out, hd)
		}
	}
	return out
}

func (h *Hub) tabUse(agent string) uint64 {
	if h.TabUse == nil {
		return 0
	}
	return h.TabUse(agent)
}

// HoldTab is a person's pause of the agent in the app's web tab it drives: their click or key there. use is TabUse as it was when they
// did: a pause of a tab the agent left meanwhile holds nothing.
func (h *Hub) HoldTab(agent, name string, use uint64) {
	if name == "" {
		name = "the person"
	}
	k := webTab(agent)
	h.mu.Lock()
	h.init()
	if h.tabUse(agent) != use {
		h.mu.Unlock()
		return
	}
	hd := h.holds[k]
	if hd != nil && hd.name == name && hd.tabUse == use {
		h.againLocked(k, hd) // their click in the tab is input to a hold taken in a watch too
		h.mu.Unlock()
		return
	}
	if hd != nil && hd.stopIdle != nil {
		hd.stopIdle()
	}
	h.holds[k] = &hold{kind: "person", name: name, since: h.now(), refused: hd != nil && hd.refused, tabUse: use}
	h.mu.Unlock()
	h.holderChanged(k)
}

// againLocked keeps a holder's further take of their hold at hk as a hold of its own, so a give-back already under way of the hold as
// it was leaves it; under h.mu.
func (h *Hub) againLocked(hk key, hd *hold) *hold {
	next := *hd
	next.last = h.now()
	h.holds[hk] = &next
	return &next
}

// PageOpen is whether agent has a page: its own browser runs, or it drives the app's web tab.
func (h *Hub) PageOpen(agent string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	h.init()
	open := h.open[key{agent, "browser"}]
	h.mu.Unlock()
	return open || h.WebTab != nil && h.WebTab(agent) != ""
}

// HeldTab is the person who holds the agent's page (its web tab, or its own browser), "" for none. The agent is being turned away by it,
// so it is told when they give it back.
func (h *Hub) HeldTab(agent string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.init()
	held := h.heldLocked(key{agent, "browser"})
	for _, hd := range held {
		hd.refused = true
	}
	if len(held) == 0 {
		return ""
	}
	return held[0].name
}

// GiveBackTab ends a person's hold of the agent's web tab, the one of use (TabUse), once release has emptied the password fields they
// typed into; a nil release empties nothing, for a page that is gone. A hold of another tab, or of the agent's own browser, stays.
func (h *Hub) GiveBackTab(agent string, use uint64, release func() error) error {
	k := webTab(agent)
	h.mu.Lock()
	h.init()
	hd := h.holds[k]
	h.mu.Unlock()
	if hd == nil || hd.tabUse != use {
		return nil
	}
	return h.giveBackOf(k, hd, release)
}

// GiveBackLeftTab ends a hold of a web tab the agent no longer uses: there is no page left to empty or give back. It may run late, so
// a hold of the tab the agent uses by then stays.
func (h *Hub) GiveBackLeftTab(agent string) {
	k := webTab(agent)
	h.mu.Lock()
	h.init()
	hd := h.holds[k]
	present := hd != nil && hd.tabUse != 0 && hd.tabUse == h.tabUse(agent)
	h.mu.Unlock()
	if hd != nil && !present {
		_ = h.giveBackOf(k, hd, nil)
	}
}

// source is k's source wherever its agent runs: the app's web tab it drives is this machine's to open, wherever the agent runs.
func (h *Hub) source(k key) (Source, error) {
	if h.tabOf(k) == "" {
		if src, remote, err := h.runnerSource(k); remote {
			return src, err
		}
	}
	if h.Open == nil {
		return nil, ErrNotOpen
	}
	return h.Open(k.agent, k.source)
}

// runnerSource is k's source over the link of the runner its agent runs on; remote is false for an agent of this machine.
func (h *Hub) runnerSource(k key) (src Source, remote bool, err error) {
	if h.Node == nil {
		return nil, false, nil
	}
	node := h.Node(k.agent)
	switch {
	case node == "":
		return nil, false, nil
	case h.Stream == nil || h.Call == nil:
		return nil, true, ErrNotOpen
	}
	return &relaySource{stream: h.Stream, call: h.Call, node: node, agent: k.agent, source: k.source}, true, nil
}

// ownSource is k's source as a watch had it: never the web tab.
func (h *Hub) ownSource(k key) (Source, error) {
	if src, remote, err := h.runnerSource(k); remote {
		return src, err
	}
	if h.Own == nil {
		return h.source(k)
	}
	return h.Own(k.agent, k.source)
}

// changed tells the view off the caller: an agent's call does not wait for its view to be worked out.
func (h *Hub) changed(agent string) {
	if h.Changed != nil {
		go h.Changed(agent)
	}
}

func (h *Hub) opened(k key) {
	h.mu.Lock()
	h.init()
	was := h.open[k]
	h.open[k] = true
	h.mu.Unlock()
	if !was {
		h.changed(k.agent)
	}
}

// Closed is an agent's source that went away without its own word, as a device shut down at its session's end.
func (h *Hub) Closed(agent, source string) {
	if h != nil {
		h.closed(key{agent, source})
	}
}

// Watched is whether a person watches agent's source now.
func (h *Hub) Watched(agent, source string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	ch := h.chans[key{agent, source}]
	h.mu.Unlock()
	if ch == nil {
		return false
	}
	ch.mu.Lock()
	defer ch.mu.Unlock()
	return len(ch.watchers) > 0
}

func (h *Hub) closed(k key) {
	h.mu.Lock()
	h.init()
	was := h.open[k] || k.source == Window && h.windows[k.agent] != nil
	delete(h.open, k)
	delete(h.told, k)
	if k.source == Window {
		delete(h.windows, k.agent)
	}
	h.mu.Unlock()
	h.endNeedOf(k, "closed")
	if was {
		h.changed(k.agent)
	}
}

// use marks k in use from now, and tells the view when that use ends.
func (h *Hub) use(k key) {
	h.mu.Lock()
	h.init()
	wasInUse := h.inUseLocked(k)
	h.used[k] = h.now()
	if stop := h.timers[k]; stop != nil {
		stop()
	}
	h.timers[k] = h.after(h.inUse(), func() { h.changed(k.agent) })
	h.mu.Unlock()
	if !wasInUse {
		h.changed(k.agent)
	}
}

func (h *Hub) inUseLocked(k key) bool {
	at, ok := h.used[k]
	return ok && h.now().Before(at.Add(h.inUse()))
}

// about is what About says agent's source shows, nil when nothing is known.
func (h *Hub) about(agent, source string) map[string]any {
	if h.About == nil {
		return nil
	}
	return h.About(agent, source)
}

// Refresh tells the view when what the agent's source shows is no longer what it was last given: its page moved, or its device runs
// another app.
func (h *Hub) Refresh(agent, source string) {
	if h == nil || h.About == nil {
		return
	}
	about := h.about(agent, source)
	k := key{agent, source}
	h.mu.Lock()
	h.init()
	was, given := h.told[k]
	h.mu.Unlock()
	if !given || !maps.Equal(was, about) { // not given yet: a view being worked out may have read it before it moved
		h.changed(agent)
	}
}

// window is the window an agent captured last (hl screen).
type window struct{ app, title string }

// Captured is the agent's capture of a native window: it names the agent's window source, and marks it in use, until Closed.
func (h *Hub) Captured(agent, app, title string) {
	if h == nil {
		return
	}
	k := key{agent, Window}
	h.mu.Lock()
	h.init()
	was := h.windows[agent]
	h.windows[agent] = &window{app, title}
	inUse := h.inUseLocked(k)
	h.mu.Unlock()
	h.use(k) // tells the view when it was not in use
	if inUse && (was == nil || *was != (window{app, title})) {
		h.changed(agent)
	}
}

// Windows is each agent with a window source.
func (h *Hub) Windows() []string {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Collect(maps.Keys(h.windows))
}

// HolderOf is the person who holds agent's source, "" for none. The agent is being turned away by it, so it is told when they give it back.
func (h *Hub) HolderOf(agent, source string) string {
	if h == nil {
		return ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.init()
	held := h.heldLocked(key{agent, source})
	for _, hd := range held {
		hd.refused = true
	}
	if len(held) == 0 {
		return ""
	}
	return held[0].name
}
