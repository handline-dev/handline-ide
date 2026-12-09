package screenpipe

import (
	"sync"
	"testing"
	"time"
)

// keyed is the fake as a page that can wait on a passkey request.
type keyed struct {
	*fake
	mu      sync.Mutex
	pending func(bool)
}

func (k *keyed) Passkeys(pending func(bool)) { k.mu.Lock(); k.pending = pending; k.mu.Unlock() }
func (k *keyed) say(p bool)                  { k.mu.Lock(); f := k.pending; k.mu.Unlock(); f(p) }

// passkeyShown is whether a1's browser row says its page waits on a passkey, once the view has followed: changed is told each change.
func passkeyShown(t *testing.T, h *Hub, changed <-chan string, want bool) {
	t.Helper()
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatalf("the view was not told the page's passkey request is %v", want)
	}
	for _, row := range h.Sources("a1") {
		if r := row.(map[string]any); r["source"] == "browser" {
			if got := r["passkey_pending"] == true; got != want {
				t.Fatalf("passkey_pending in %v, want %v", r, want)
			}
			return
		}
	}
	t.Fatal("a1 has no browser row")
}

// waiting and settled are whether a page waits on a passkey request.
const waiting, settled = true, false

// A watched page's pending passkey request is in the agent's view while it lasts and while the page is watched, for a source on this
// machine and one on a runner alike.
func TestAPendingPasskeyRequestIsInTheViewWhileWatched(t *testing.T) {
	for _, onRunner := range []bool{false, true} {
		w := newWorld(t)
		src := &keyed{fake: &fake{}}
		open := func(agent, source string) (Source, error) {
			if agent != "a1" {
				return nil, ErrNotOpen
			}
			return src, nil
		}
		w.hub.Open = open
		if onRunner {
			l := &link{on: map[string]func(map[string]any){}, runner: &Streams{Open: open}}
			w.hub.Stream, w.hub.Call = l.Stream, l.Call
			w.hub.Node = func(string) string { return "n1" }
			w.hub.Open = func(string, string) (Source, error) { return w.src, nil } // the master's own: never this agent's
		}
		changed := make(chan string, 16)
		w.hub.Changed = func(agent string) { changed <- agent }
		c := dial(t, w.founder, "founder")
		result(t, c.call("screen.attach", page))
		for len(changed) > 0 {
			<-changed
		}
		src.say(waiting)
		passkeyShown(t, w.hub, changed, waiting)
		src.say(settled)
		passkeyShown(t, w.hub, changed, settled)
		src.say(waiting)
		passkeyShown(t, w.hub, changed, waiting)
		result(t, c.call("screen.detach", page))
		passkeyShown(t, w.hub, changed, settled)
	}
}
