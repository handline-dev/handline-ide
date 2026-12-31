package screenpipe

import "time"

// DefaultIdleGiveBack is how long a person's hold lasts with no input from them, when IdleGiveBack is nil.
const DefaultIdleGiveBack = 30 * time.Second

func (h *Hub) idleFor(agent string) time.Duration {
	if h.IdleGiveBack == nil {
		return DefaultIdleGiveBack
	}
	return h.IdleGiveBack(agent)
}

// idleLocked waits idle, under h.mu, before it looks whether hd, the hold of k kept at hk, has had input since; 0 waits for nothing.
func (h *Hub) idleLocked(hk, k key, hd *hold, idle time.Duration) {
	hd.stopIdle = nil
	if idle > 0 {
		if hd.first == nil {
			hd.first = hd
		}
		first := hd.first
		hd.stopIdle = h.after(idle, func() { h.idleCheck(hk, k, first) })
	}
}

// idleCheck gives back the hold first taken as first when its holder has sent no input for as long as the agent's setting says now, and
// else waits out the rest.
func (h *Hub) idleCheck(hk, k key, first *hold) {
	idle := h.idleFor(k.agent)
	h.mu.Lock()
	hd := h.holds[hk]
	if hd == nil || hd.first != first {
		h.mu.Unlock()
		return
	}
	if left := idle - h.now().Sub(hd.last); idle <= 0 || left > 0 {
		h.idleLocked(hk, k, hd, left)
		h.mu.Unlock()
		return
	}
	ch := h.chans[k]
	h.mu.Unlock()
	if typed(ch) {
		h.mu.Lock()
		if now := h.holds[hk]; now != nil && now.first == first {
			h.idleLocked(hk, k, now, idle)
		}
		h.mu.Unlock()
		return
	}
	h.giveBackHold(hk, k, hd, ch)
	h.mu.Lock()
	if now := h.holds[hk]; now != nil && now != hd && now.first == first { // taken again meanwhile: it waits its idle time anew
		h.idleLocked(hk, k, now, idle)
	}
	h.mu.Unlock()
}

// typed is whether ch's source has a password field its holder typed into and did not submit; one that cannot tell has none.
func typed(ch *channel) bool {
	if ch == nil {
		return false
	}
	ch.mu.Lock()
	src := ch.src
	live := ch.started && !ch.stopped
	ch.mu.Unlock()
	t, ok := src.(Typer)
	if !live || !ok {
		return false
	}
	yes, err := t.Typed()
	return err == nil && yes
}

// giveBackHold gives hd, the hold of k kept at hk, back once what its holder typed is cleared.
func (h *Hub) giveBackHold(hk, k key, hd *hold, ch *channel) {
	if err := h.giveBackOf(hk, hd, func() error { return h.release(k, ch, hk != k) }); err != nil {
		h.logf("screen: %s's hold of %s's %s stays: %v", hd.name, k.agent, k.source, err)
	}
}

// Spoke is a person's chat message to agent, sent from any of their devices: each of its screens they hold goes back to it. A hold kept
// only by name (a click in the app's web tab) is theirs when the name is the one they sent under.
func (h *Hub) Spoke(agent, person, name string) {
	if h == nil {
		return
	}
	browser := key{agent, "browser"}
	for _, at := range [][2]key{{browser, browser}, {webTab(agent), browser}, {{agent, "sim"}, {agent, "sim"}}} {
		hk, k := at[0], at[1]
		h.mu.Lock()
		h.init()
		hd, ch := h.holds[hk], h.chans[k]
		h.mu.Unlock()
		if hd != nil && (hd.person == person || hd.person == "" && hd.name == name) {
			h.giveBackHold(hk, k, hd, ch)
		}
	}
}
