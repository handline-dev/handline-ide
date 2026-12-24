package webtab

import (
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/protocol/rpc"
)

// phone is a device that watches and takes over an agent's page but never serves tabs: what it last said of its view and when the person
// last pressed or typed in it.
type phone struct {
	used int64 // unix ms; 0 when it has not said
	view screenpipe.View
}

// holderTold is the params of webtab_holder: who holds tab, and the size of their view when they took it with one.
func holderTold(tab, name string, view *screenpipe.View) map[string]any {
	told := map[string]any{"tab": tab, "name": orNil(name)}
	if view != nil && name != "" {
		told["view"] = map[string]any{"width": view.Width, "height": view.Height, "touch": view.Touch}
	}
	return told
}

// viewCall is webtab.view: a device of the owner's that does not serve tabs says its view and when it was last used. An agent's new
// page opens at that size while it is the device used last. It starts the ping that ends it (and a hold taken on it) once it answers none.
func (t *Tabs) viewCall(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	conn := c.Root()
	if conn.Server().Transport == "local" {
		return nil, rpc.Refused("the app that serves tabs says its use there (webtab.serve)", "role", "")
	}
	if c.Door == rpc.RelayDoor {
		return nil, rpc.Refused(rpc.SameNetworkOnly, "relay", "")
	}
	t.mu.Lock()
	serving := t.hosts[conn] != nil
	t.mu.Unlock()
	if serving {
		return nil, rpc.Refused("this connection serves tabs (webtab.serve)", "role", "")
	}
	if stop, _ := p["stop"].(bool); stop {
		t.mu.Lock()
		delete(t.phones, conn)
		t.mu.Unlock()
		return map[string]any{"accepted": true, "said": "no longer counted as used"}, nil
	}
	view, err := screenpipe.ViewOf(p)
	if err != nil {
		return nil, err
	}
	if view == nil {
		return nil, rpc.BadParam("width and height are required", "width")
	}
	used, _ := num(p["used"])
	if used > float64(time.Now().Add(time.Hour).UnixMilli()) {
		return nil, rpc.BadParam("used is when the person last pressed or typed, in unix ms", "used")
	}
	t.mu.Lock()
	ph := t.phones[conn]
	if ph == nil {
		ph = &phone{}
		t.phones[conn] = ph
		conn.OnClose(func() {
			t.mu.Lock()
			delete(t.phones, conn)
			t.mu.Unlock()
		})
	}
	ph.used, ph.view = max(ph.used, int64(used)), *view
	t.mu.Unlock()
	conn.KeepAlive(t.alive())
	return map[string]any{"accepted": true, "said": "view noted"}, nil
}

// usedPhoneLocked is the phone the person used after the app first offered a new page (the one used last), with its view; nil when an
// app was used last or none has been used. A phone on the relay is never counted: it cannot watch a page. Under mu.
func (t *Tabs) usedPhoneLocked(cands []*rpc.Conn) (*rpc.Conn, screenpipe.View) {
	var best *rpc.Conn
	for c, ph := range t.phones {
		if ph.used == 0 || c.Door == rpc.RelayDoor || isDone(c) || t.hosts[c] != nil {
			continue
		}
		if best == nil || ph.used > t.phones[best].used {
			best = c
		}
	}
	if best == nil || len(cands) == 0 || t.phones[best].used <= t.hosts[cands[0]].used {
		return nil, screenpipe.View{}
	}
	return best, t.phones[best].view
}

// tellPhone tells the phone a page was opened for agent at its size, so it shows the page's row; a nil phone is told nothing.
func (t *Tabs) tellPhone(c *rpc.Conn, agent, tab string) {
	if c == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.phones[c] != nil {
		t.tellToLocked(c, "webtab_page", map[string]any{"agent": agent, "tab": tab})
	}
}
