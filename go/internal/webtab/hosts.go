package webtab

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/protocol/rpc"
)

// DefaultAnswer is how long an app has to answer an agent's open before the next app is asked; the last app asked has the whole Wait.
const DefaultAnswer = 3 * time.Second

// DefaultGrace is how long the tabs of a network connection that ended are kept for the same app coming back.
const DefaultGrace = 15 * time.Second

// DefaultAlive is how long a network connection serving tabs may answer no ping before it counts as gone.
const DefaultAlive = 10 * time.Second

// host is an app's connection that serves web tabs (webtab.serve).
type host struct {
	app, machine string
	local        bool
	used         int64 // when the person last pressed or typed in the app, in unix ms; 0 when it has not said
	order        int   // when it began serving, among the serves counted
	readies      bool  // it answers webtab_go; an app from before that does not
}

func (t *Tabs) answerWait() time.Duration {
	if t.Answer > 0 {
		return t.Answer
	}
	return DefaultAnswer
}

func (t *Tabs) grace() time.Duration {
	if t.Grace > 0 {
		return t.Grace
	}
	return DefaultGrace
}

func (t *Tabs) alive() time.Duration {
	if t.Alive > 0 {
		return t.Alive
	}
	return DefaultAlive
}

// candidatesLocked are the serving apps in the order an agent's new page is offered: the one the person used last first, and among
// those never used the app on this machine, then the one that began serving last; under mu.
func (t *Tabs) candidatesLocked() []*rpc.Conn {
	out := make([]*rpc.Conn, 0, len(t.hosts))
	for c := range t.hosts {
		if t.appDoorCanServe(c) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := t.hosts[out[i]], t.hosts[out[j]]
		switch {
		case a.used != b.used:
			return a.used > b.used
		case a.local != b.local:
			return a.local
		}
		return a.order > b.order
	})
	return out
}

// hereLocked is the app the person uses now, nil when none has said it was used: where an agent's page belongs; under mu.
func (t *Tabs) hereLocked() *rpc.Conn {
	all := t.candidatesLocked()
	if len(all) == 0 || t.hosts[all[0]].used == 0 {
		return nil
	}
	return all[0]
}

// tellToLocked queues one notice to the app on conn under mu, so it hears changes in the order they were made; one goroutine sends
// while any wait. A nil conn is told nothing.
func (t *Tabs) tellToLocked(conn *rpc.Conn, method string, params map[string]any) {
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if conn == nil || err != nil {
		return
	}
	q := t.outbox[conn]
	if q == nil {
		q = &queue{}
		t.outbox[conn] = q
	}
	q.bodies = append(q.bodies, b)
	if q.sending {
		return
	}
	q.sending = true
	q.sent = make(chan struct{})
	go func() {
		for {
			t.mu.Lock()
			if len(q.bodies) == 0 {
				q.sending = false
				close(q.sent)
				if t.outbox[conn] == q {
					delete(t.outbox, conn)
				}
				t.mu.Unlock()
				return
			}
			b := q.bodies[0]
			q.bodies = q.bodies[1:]
			t.mu.Unlock()
			conn.SendRaw(b)
		}
	}()
}

// noticesSent waits until the notices queued to conn so far are on the wire, for at most the answer wait, so a reply sent after
// it reaches the app after them.
func (t *Tabs) noticesSent(conn *rpc.Conn) {
	t.mu.Lock()
	var sent chan struct{}
	if q := t.outbox[conn]; q != nil && q.sending {
		sent = q.sent
	}
	t.mu.Unlock()
	if sent == nil {
		return
	}
	select {
	case <-sent:
	case <-time.After(t.answerWait()):
	}
}

// tellTabLocked tells the app of tab id; a tab gone or away is told nothing; under mu.
func (t *Tabs) tellTabLocked(id, method string, params map[string]any) {
	if tab, ok := t.tabs[id]; ok && !tab.away {
		t.tellToLocked(tab.conn, method, params)
	}
}

// tellTab is tellTabLocked taking mu.
func (t *Tabs) tellTab(id, method string, params map[string]any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tellTabLocked(id, method, params)
}

// retellLocked tells the app of tab id who uses it, who holds it and whether it is watched, as it may not know: under mu.
func (t *Tabs) retellLocked(id string) {
	a := t.users[id]
	if a == "" {
		return
	}
	t.tellUserLocked(id, a)
	if t.taken[id] && t.holders[id] != "" {
		var view *screenpipe.View
		if v, ok := t.views[id]; ok {
			view = &v
		}
		t.tellTabLocked(id, "webtab_holder", holderTold(id, t.holders[id], view))
	}
	if w := t.watches[a]; w != nil && w.tab == id && t.screenServedLocked(id) {
		t.tellTabLocked(id, "webtab_watch", map[string]any{"tab": id, "on": true})
	}
}

// screenServedLocked reports whether the tab's app can serve a live screen. The caller holds mu.
func (t *Tabs) screenServedLocked(id string) bool {
	tab, ok := t.tabs[id]
	return ok && !tab.away && t.hosts[tab.conn] != nil && tab.conn.Door != rpc.RelayDoor
}

func (t *Tabs) serve(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	conn, key := c.Root(), appKey(c)
	if stop, _ := p["stop"].(bool); stop {
		t.mu.Lock()
		if t.hosts[conn] != nil {
			delete(t.hosts, conn)
			t.broadcast()
		}
		t.mu.Unlock()
		return map[string]any{"accepted": true, "said": "no longer serving web tabs"}, nil
	}
	used, _ := num(p["used"])
	t.mu.Lock()
	h := t.hosts[conn]
	if h == nil {
		t.served++
		h = &host{app: key, machine: t.machineOf(c), local: key == "local", order: t.served}
		t.hosts[conn] = h
		conn.OnClose(func() {
			t.mu.Lock()
			if t.hosts[conn] != nil {
				delete(t.hosts, conn)
				t.broadcast()
			}
			t.mu.Unlock()
		})
	}
	h.used = max(h.used, int64(used))
	h.readies, _ = p["readies"].(bool)
	for id, tab := range t.tabs { // a window that came back is told who uses its tabs again, and which are watched
		if tab.conn == conn && !tab.away {
			t.retellLocked(id)
		}
	}
	t.broadcast()
	t.mu.Unlock()
	if conn.Server().Transport != "local" {
		conn.KeepAlive(t.alive())
	}
	return map[string]any{"accepted": true, "said": "serving web tabs"}, nil
}
