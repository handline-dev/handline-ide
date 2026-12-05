package screenpipe

import (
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
	// Own is this machine's sources without the web tab an agent drives, where a hold taken in a watch is cleared; nil is Open.
	Own Opener
	// TabHolder is told who holds the agent's web tab now, "" when nobody does: the app shows the same holder and pauses the page; nil
	// tells no one.
	TabHolder func(agent, name string)
	// Look is told each act on a web tab's page, the reading kinds too, with the target's box or nil for the whole page; nil tells no one.
	Look func(agent, kind string, box any)
	// InUse is how long a source is in use after an agent's action; 0 is DefaultInUse.
	InUse time.Duration
	// Now and After are the clock: After runs f once d has passed, and gives back what stops it. nil is the real one.
	Now   func() time.Time
	After func(d time.Duration, f func()) (stop func())

	mu     sync.Mutex
	chans  map[key]*channel
	holds  map[key]*hold
	used   map[key]time.Time
	open   map[key]bool // a source of the agent's own that runs; the app's web tab it drives is WebTab's, never here
	timers map[key]func()
	conns  map[*rpc.Conn]map[key]bool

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
// which its holder's leaving gives back.
type hold struct {
	kind, name string
	since      time.Time
	refused    bool
	watched    bool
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

// HoldTab is a person's pause of the agent in the app's web tab it drives: their click or key there.
func (h *Hub) HoldTab(agent, name string) {
	if name == "" {
		name = "the person"
	}
	k := webTab(agent)
	h.mu.Lock()
	h.init()
	if hd := h.holds[k]; hd != nil && hd.name == name {
		h.mu.Unlock()
		return
	}
	refused := h.holds[k] != nil && h.holds[k].refused
	h.holds[k] = &hold{kind: "person", name: name, since: h.now(), refused: refused}
	h.mu.Unlock()
	h.holderChanged(k)
	h.changed(agent)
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

// GiveBackTab ends a person's hold of the agent's web tab once release has emptied the password fields they typed into; a nil release
// empties nothing, for a page that is gone or that the agent left. A hold of the agent's own browser stays.
func (h *Hub) GiveBackTab(agent string, release func() error) error {
	err := h.giveBackWith(webTab(agent), release)
	if err == nil {
		h.changed(agent)
	}
	return err
}

// source is k's source wherever its agent runs.
func (h *Hub) source(k key) (Source, error) {
	if h.Node != nil {
		if node := h.Node(k.agent); node != "" {
			if h.Stream == nil || h.Call == nil {
				return nil, ErrNotOpen
			}
			return &relaySource{stream: h.Stream, call: h.Call, node: node, agent: k.agent, source: k.source}, nil
		}
	}
	if h.Open == nil {
		return nil, ErrNotOpen
	}
	return h.Open(k.agent, k.source)
}

// ownSource is k's source as a watch had it: never the web tab.
func (h *Hub) ownSource(k key) (Source, error) {
	if h.Own == nil || h.Node != nil && h.Node(k.agent) != "" {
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
	was := h.open[k]
	delete(h.open, k)
	h.mu.Unlock()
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

// Sources is the agent's open sources and whether each is in use (AgentView.screens).
func (h *Hub) Sources(agent string) []any {
	out := []any{}
	if h == nil {
		return out
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.init()
	for _, s := range Sources {
		k := key{agent, s}
		tab := ""
		if s == "browser" && h.WebTab != nil {
			tab = h.WebTab(agent)
		}
		if h.open[k] || tab != "" { // a browser has a page while its own runs or it drives a web tab
			row := map[string]any{"source": s, "in_use": h.inUseLocked(k)}
			if tab != "" {
				row["web_tab"] = tab
			}
			out = append(out, row)
		}
	}
	return out
}
