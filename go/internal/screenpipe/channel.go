package screenpipe

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// frameWithin is how long an attach waits for a source's first frame before it answers with none.
const frameWithin = 3 * time.Second

// channel is one source being watched: its watchers, the last frame it sent, and the goroutine that sends frames to them. A watcher is
// added in the same step that finds or makes the channel, so the last one leaving and a new one arriving never cross.
type channel struct {
	ready chan struct{} // closed once Start has answered; err is its error
	err   error
	done  chan struct{} // closed when the channel stops
	kick  chan struct{} // a frame waits to be sent

	mu       sync.Mutex
	src      Source
	started  bool   // Start succeeded: Stop is the stopper's to call
	tab      bool   // the source is the app's web tab the agent drove when it started
	tabUse   uint64 // Hub.TabUse of that tab then
	stopped  bool
	watchers map[*rpc.Conn]*watcher
	last     *Frame
	seq      int64
	first    chan struct{} // closed at the first frame
	passkey  bool          // the source's page waits on a passkey request (PasskeySource)
	changed  func()        // tells the agent's view
}

type watcher struct {
	name    string // the caller's name, for the hold that ends when its holder no longer watches
	as      string // the agent the caller named, which its notices call the agent: another person's agent for a watch of a seat of it
	live    bool   // the attach's reply and queued notices were sent
	busy    bool   // a frame is being written to it
	sent    int64  // the newest frame it was given
	pending []watchNotice
}

// join adds c to k's watchers, told of it as agent as, making the channel and starting its source when there is none; it answers once
// the source has started.
func (h *Hub) join(c *rpc.Conn, k key, as string) (*channel, error) {
	h.mu.Lock()
	h.init()
	ch := h.chans[k]
	made := ch == nil
	if made {
		ch = &channel{ready: make(chan struct{}), done: make(chan struct{}), kick: make(chan struct{}, 1),
			watchers: map[*rpc.Conn]*watcher{}, first: make(chan struct{}), changed: func() { h.changed(k.agent) }}
		h.chans[k] = ch
	}
	ch.mu.Lock()
	ch.watchers[c] = &watcher{name: HolderName(c), as: as} // a second attach on one connection is the same watcher, answered afresh
	ch.mu.Unlock()
	keys := h.conns[c]
	if keys == nil {
		keys = map[key]bool{}
		h.conns[c] = keys
		c.OnClose(func() { h.hangUp(c) })
	}
	keys[k] = true
	h.mu.Unlock()
	if made {
		h.start(k, ch)
	}
	<-ch.ready
	ch.mu.Lock()
	err, stopped := ch.err, ch.stopped
	ch.mu.Unlock()
	if err == nil && stopped { // it ended or was left before this watcher could be answered
		err = ErrNotOpen
	}
	if err != nil {
		h.leave(c, k)
		return nil, err
	}
	return ch, nil
}

// start opens and starts k's source for the channel just made.
func (h *Hub) start(k key, ch *channel) {
	go h.send(k, ch)
	src, err := h.source(k)
	if err == nil {
		_, tab := src.(TabSource)
		use := uint64(0)
		if tab {
			use = h.tabUse(k.agent)
		}
		ch.mu.Lock()
		ch.src, ch.tab, ch.tabUse = src, tab, use
		ch.mu.Unlock()
		if p, ok := src.(PasskeySource); ok {
			p.Passkeys(ch.notePasskey)
		}
		err = src.Start(func(f Frame) { h.frame(ch, f) }, func() { h.ended(k, ch, true) })
	}
	ch.mu.Lock()
	ch.err = err
	ch.started = err == nil
	stopped := ch.stopped // stopped while it started: the stop could not reach it
	ch.mu.Unlock()
	switch {
	case err != nil:
		h.drop(k, ch)
		ch.stop()
		if errors.Is(err, ErrNotOpen) && !ch.tab {
			h.closed(k)
		}
	case stopped:
		src.Stop()
	default:
		if !ch.tab {
			h.opened(k)
		}
		go h.Follow(k.agent) // the agent took or let go of a tab while it started
	}
	close(ch.ready)
}

// frame keeps f as the newest and wakes the sender: a watcher slower than the source misses frames, and holds up nothing else.
func (h *Hub) frame(ch *channel, f Frame) {
	ch.mu.Lock()
	ch.seq++
	ch.last = &f
	if ch.seq == 1 {
		close(ch.first)
	}
	ch.mu.Unlock()
	ch.wake()
}

// notePasskey keeps whether the source's page waits on a passkey request, and tells the view when that changes.
func (ch *channel) notePasskey(pending bool) {
	ch.mu.Lock()
	was := ch.passkey
	if !ch.stopped {
		ch.passkey = pending
	}
	now := ch.passkey
	ch.mu.Unlock()
	if now != was {
		ch.changed()
	}
}

func (ch *channel) wake() {
	select {
	case ch.kick <- struct{}{}:
	default:
	}
}

// send gives each live watcher the newest frame it lacks, each as a write of its own: a watcher still writing the last one is skipped
// and caught up when it is done, so no watcher waits on another.
func (h *Hub) send(k key, ch *channel) {
	for {
		select {
		case <-ch.done:
			return
		case <-ch.kick:
		}
		ch.mu.Lock()
		if ch.last == nil {
			ch.mu.Unlock()
			continue
		}
		seq, last := ch.seq, *ch.last
		var to []teller
		for c, w := range ch.watchers {
			if w.live && !w.busy && w.sent < seq {
				w.busy, w.sent = true, seq
				to = append(to, teller{c, w})
			}
		}
		ch.mu.Unlock()
		if len(to) == 0 {
			continue
		}
		lines := map[string][]byte{}
		for _, o := range to {
			if _, ok := lines[o.w.as]; !ok {
				lines[o.w.as], _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "screen_frame", "params": frameParams(k, o.w.as, seq, last)})
			}
		}
		for _, o := range to {
			b := lines[o.w.as]
			if b == nil {
				ch.mu.Lock()
				o.w.busy = false
				ch.mu.Unlock()
				continue
			}
			go func() {
				o.c.SendRaw(b)
				ch.mu.Lock()
				o.w.busy = false
				behind := o.w.sent < ch.seq
				ch.mu.Unlock()
				if behind {
					ch.wake()
				}
			}()
		}
	}
}

// teller is a watcher with its connection, to tell it something.
type teller struct {
	c *rpc.Conn
	w *watcher
}

type watchNotice struct {
	method string
	params map[string]any
}

// stage queues the notice for watchers still attaching and returns those ready to receive it.
func (ch *channel) stage(notice watchNotice) []teller {
	ch.mu.Lock()
	defer ch.mu.Unlock()
	var to []teller
	for c, w := range ch.watchers {
		if w.live {
			to = append(to, teller{c, w})
		} else {
			w.queue(notice)
		}
	}
	return to
}

func (w *watcher) queue(notice watchNotice) {
	if len(w.pending) == maxWaiting {
		// An action burst must not leave the holder from the reply stuck on screen.
		drop := slices.IndexFunc(w.pending, func(n watchNotice) bool { return n.method == "screen_action" })
		drop = max(0, drop)
		w.pending = slices.Delete(w.pending, drop, drop+1)
	}
	w.pending = append(w.pending, notice)
}

// activate drains the notices behind the reply before letting new notices and frames go directly to this watcher.
func (ch *channel) activate(c *rpc.Conn, seq int64) {
	ch.mu.Lock()
	w := ch.watchers[c]
	if w == nil {
		ch.mu.Unlock()
		return
	}
	for len(w.pending) > 0 {
		pending := w.pending
		w.pending = nil
		ch.mu.Unlock()
		for _, notice := range pending {
			if line := notice.line(w.as); line != nil && !c.SendRaw(line) {
				c.HangUp()
				return
			}
		}
		ch.mu.Lock()
	}
	w.live, w.sent = true, seq // its reply carried frame seq: any newer one follows
	ch.mu.Unlock()
	ch.wake()
}

func frameParams(k key, as string, seq int64, f Frame) map[string]any {
	p := frameWire(f)
	p["agent"], p["source"], p["seq"] = as, k.source, seq
	return p
}

func (notice watchNotice) line(as string) []byte {
	params := maps.Clone(notice.params)
	params["agent"] = as
	line, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": notice.method, "params": params})
	return line
}

// notify sends the notice to each watcher, with the agent name that watcher used.
func notify(to []teller, notice watchNotice) {
	lines := map[string][]byte{}
	for _, o := range to {
		b, ok := lines[o.w.as]
		if !ok {
			b = notice.line(o.w.as)
			lines[o.w.as] = b
		}
		if b != nil {
			o.c.SendRaw(b)
		}
	}
}

// stop stops ch once: the sender ends, and the source if it has started (else start stops it when it does).
func (ch *channel) stop() {
	ch.mu.Lock()
	if ch.stopped {
		ch.mu.Unlock()
		return
	}
	ch.stopped = true
	src, started, passkey := ch.src, ch.started, ch.passkey
	ch.passkey = false
	ch.mu.Unlock()
	close(ch.done)
	if started {
		src.Stop()
	}
	if passkey { // nobody watches it now: nobody is told it waits
		ch.changed()
	}
}

// drop takes ch out of the hub with all its watchers, leaving them on ch so an attach reply can still reach them.
func (h *Hub) drop(k key, ch *channel) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.dropLocked(k, ch)
}

// dropLocked is drop under h.mu.
func (h *Hub) dropLocked(k key, ch *channel) bool {
	if h.chans[k] != ch {
		return false
	}
	delete(h.chans, k)
	ch.mu.Lock()
	for c := range ch.watchers {
		delete(h.conns[c], k)
	}
	ch.mu.Unlock()
	return true
}

// ended is a watch that ended, gone when its source went away: its watchers are told, and a gone own source is no longer open. A
// relayed one can say so twice.
func (h *Hub) ended(k key, ch *channel, gone bool) {
	// Looked at as the watch is taken out, before its watchers hear of the end: another's take after it is another hold, which stays.
	h.mu.Lock()
	hd, tabHold := h.holds[k], h.holds[webTab(k.agent)]
	dropped := h.dropLocked(k, ch)
	h.mu.Unlock()
	ch.stop()
	ch.mu.Lock()
	wasTab, use := ch.tab, ch.tabUse
	ch.mu.Unlock()
	own := gone && !wasTab // a web tab's end leaves the agent's own browser as it was
	if !dropped {
		h.mu.Lock()
		none := h.chans[k] == nil
		h.mu.Unlock()
		if none && own { // it died as its last watcher left
			h.closed(k)
		}
		return
	}
	notice := watchNotice{"screen_ended", map[string]any{"source": k.source}}
	notify(ch.stage(notice), notice)
	if own {
		h.closed(k)
	}
	if hd != nil {
		h.mu.Lock()
		now := h.chans[k]
		h.mu.Unlock()
		if err := h.giveBackOf(k, hd, func() error { return h.release(k, now, notTab) }); err != nil {
			h.logf("screen: %s's %s ended while held, and what the holder typed could not be cleared: %v", k.agent, k.source, err)
		}
	}
	// A hold of the tab this watch showed, taken in a watch: emptied while the tab is still the agent's. One of another use of a tab is
	// not this watch's to end.
	if wasTab && tabHold != nil && tabHold.watched && tabHold.tabUse == use && use == h.tabUse(k.agent) {
		if err := h.giveBackOf(webTab(k.agent), tabHold, func() error { return h.release(k, nil, asTab) }); err != nil {
			h.logf("screen: %s's web tab was given back with what its holder typed: %v", k.agent, err)
			_ = h.giveBackOf(webTab(k.agent), tabHold, nil)
		}
		h.changed(k.agent)
	}
}

// stage stages a notice for the current channel before it can be dropped.
func (h *Hub) stage(k key, notice watchNotice) []teller {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stageLocked(k, notice)
}

func (h *Hub) stageLocked(k key, notice watchNotice) []teller {
	ch := h.chans[k]
	if ch == nil {
		return nil
	}
	return ch.stage(notice)
}

// leave takes c off k's watchers; the last one stops the source, and a holder who no longer watches gives it back.
func (h *Hub) leave(c *rpc.Conn, k key) {
	h.mu.Lock()
	ch := h.chans[k]
	delete(h.conns[c], k)
	var w *watcher
	empty, stillWatches := false, false
	if ch != nil {
		ch.mu.Lock()
		w = ch.watchers[c]
		delete(ch.watchers, c)
		empty = len(ch.watchers) == 0
		for _, o := range ch.watchers {
			if w != nil && o.name == w.name {
				stillWatches = true
			}
		}
		ch.mu.Unlock()
		if empty {
			delete(h.chans, k)
		}
	}
	hk, hd := k, h.holds[k]
	if tk := webTab(k.agent); hd == nil && k.source == "browser" && h.holds[tk] != nil && h.holds[tk].watched { // a web tab taken in a watch
		hk, hd = tk, h.holds[tk]
	}
	h.mu.Unlock()
	if h.looked != nil {
		h.looked()
	}
	if w != nil && !stillWatches && hd != nil && hd.name == w.name {
		if err := h.giveBackOf(hk, hd, func() error { return h.release(k, ch, hk != k) }); err != nil {
			h.logf("screen: %s stopped watching %s's %s and it stays held: %v", w.name, k.agent, k.source, err)
		}
	}
	if empty {
		ch.stop()
	}
}

// release clears what a holder typed into k's source: through ch, its watch, while that runs, else through one opened for it: the web
// tab with tab, else the agent's own. A source that is not open has nothing to clear.
func (h *Hub) release(k key, ch *channel, tab bool) error {
	var src Source
	if ch != nil {
		ch.mu.Lock()
		if ch.started && !ch.stopped {
			src = ch.src
		}
		ch.mu.Unlock()
	}
	if src == nil {
		var err error
		open := h.ownSource
		if tab {
			open = h.source
		}
		if src, err = open(k); errors.Is(err, ErrNotOpen) {
			return nil
		} else if err != nil {
			return err
		}
		defer src.Stop()
	}
	if err := src.Release(); err != nil && !errors.Is(err, ErrNotOpen) {
		return err
	}
	return nil
}

// giveBackWith ends k's hold once release has cleared what its holder typed (a hold that cannot be cleared stays): watchers are told,
// and an agent turned away meanwhile hears it may go on. A nil release clears nothing (the page is gone).
func (h *Hub) giveBackWith(k key, release func() error) error {
	return h.giveBackOf(k, nil, release)
}

// giveBackOf is giveBackWith of k's hold when it is want, of whichever it is for a nil want.
func (h *Hub) giveBackOf(k key, want *hold, release func() error) error {
	h.mu.Lock()
	hd := h.holds[k]
	h.mu.Unlock()
	if hd == nil || want != nil && hd != want {
		return nil
	}
	if release == nil {
		release = func() error { return nil }
	}
	if err := release(); err != nil {
		return fmt.Errorf("the password fields %s typed into could not be emptied: %w", hd.name, err)
	}
	h.mu.Lock()
	gone := h.holds[k] == hd
	if gone {
		delete(h.holds, k)
		if hd.stopIdle != nil {
			hd.stopIdle()
		}
	}
	h.mu.Unlock()
	if !gone { // taken again meanwhile
		return nil
	}
	h.holderChanged(k)
	if (k.source == "browser" || k.source == "webtab") && h.GaveBack != nil {
		go h.GaveBack(k.agent, hd.name)
	}
	if hd.refused && h.Tell != nil {
		h.Tell(k.agent, hd.name+" gave the "+pageWord(k.source)+" back")
	}
	return nil
}

// holder is the spec's ScreenHolder of k: the person or device holding it, else the agent.
func (h *Hub) holder(k key) map[string]any {
	holder, _ := h.whoHas(k)
	return holder
}

func (h *Hub) holderChanged(k key) {
	h.settleNeed(k)
	if k.source == "webtab" { // told as its browser's holder
		if h.TabHolder != nil {
			h.tabMu.Lock() // one at a time, each reading the hold as it is now: the last told is the latest
			h.mu.Lock()
			name, view := "", (*View)(nil)
			if hd := h.holds[k]; hd != nil {
				name, view = hd.name, hd.view
			}
			h.mu.Unlock()
			h.TabHolder(k.agent, name, view)
			h.tabMu.Unlock()
		}
		k.source = "browser"
	}
	notice := watchNotice{"screen_holder", map[string]any{"source": k.source, "holder": h.holder(k)}}
	notify(h.stage(k, notice), notice)
	h.changed(k.agent) // AgentView.screens carries the holder
}

func (h *Hub) logf(format string, args ...any) {
	if h.Log != nil {
		h.Log(format, args...)
	}
}

// tabOf is the web tab k's source is, "" for none.
func (h *Hub) tabOf(k key) string {
	if k.source != "browser" || h.WebTab == nil {
		return ""
	}
	return h.WebTab(k.agent)
}

// Follow ends the watch of agent's browser when it no longer shows what the agent drives (its own browser, or the app's web tab), so
// its watchers attach again to the one it drives now.
func (h *Hub) Follow(agent string) {
	k := key{agent, "browser"}
	h.mu.Lock()
	ch := h.chans[k]
	h.mu.Unlock()
	if ch == nil {
		return
	}
	ch.mu.Lock()
	was, started := ch.tab, ch.started
	ch.mu.Unlock()
	if started && was != (h.tabOf(k) != "") {
		h.ended(k, ch, false) // the agent's own browser still runs, or was never watched
	}
}
