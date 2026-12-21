// Package presence is who is here now: a person is here while any of their devices holds a connection open to this daemon, or, for
// the owner, while the app on this machine holds its local one. Each connection may report the workspace whose office it has open
// (presence.office). All of it lives in memory only and goes with the connection.
package presence

import (
	"strings"
	"sync"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// Phone is the office of a person whose only connections are phones and none of them reported one.
const Phone = "phone"

// conn is one open connection of a person's.
type conn struct {
	person   string
	phone    bool   // a phone-kind device's (devices.kind ios or android)
	office   string // the workspace key it reported, "" for none
	reported int64  // the order of its last report among every connection's; 0 before one
}

// Tracker keeps the open connections of people.
type Tracker struct {
	// Changed, when set, is told that a person's here or office changed; it runs outside the tracker's lock.
	Changed func()
	// Phone, when set, says whether the paired device id is a phone; unset, none is.
	Phone func(device string) bool

	mu     sync.Mutex
	conns  map[*rpc.Conn]*conn
	hooked map[*rpc.Conn]bool // the connections whose close is hooked, once each
	order  int64
}

func New() *Tracker { return &Tracker{conns: map[*rpc.Conn]*conn{}, hooked: map[*rpc.Conn]bool{}} }

// State is a person's presence: here, and the office they have open ("" for none, else a workspace key or Phone).
type State struct {
	Here   bool
	Office string
}

// Of is person's presence.
func (t *Tracker) Of(person string) State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ofLocked(person)
}

func (t *Tracker) ofLocked(person string) State {
	var st State
	var newest *conn
	allPhones := true
	for _, c := range t.conns {
		if c.person != person {
			continue
		}
		st.Here = true
		allPhones = allPhones && c.phone
		if c.reported > 0 && (newest == nil || c.reported > newest.reported) {
			newest = c
		}
	}
	switch {
	case newest != nil:
		st.Office = newest.office
	case st.Here && allPhones:
		st.Office = Phone
	}
	return st
}

// Here is whether person is here now and the office they have open, "" for none: Of as people.list reads it.
func (t *Tracker) Here(person string) (bool, string) {
	st := t.Of(person)
	return st.Here, st.Office
}

// change runs f under the lock and tells Changed when person's presence moved.
func (t *Tracker) change(person string, f func()) {
	t.mu.Lock()
	was := t.ofLocked(person)
	f()
	now := t.ofLocked(person)
	t.mu.Unlock()
	if was != now && t.Changed != nil {
		t.Changed()
	}
}

// Hello wraps hello: a connection whose hello proves a person (a paired device, or the owner's app on the local socket) counts as theirs
// until it closes or a later hello proves someone else.
func (t *Tracker) Hello(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		res, err := next(c, p)
		root := c.Root()
		person, device := personOf(root) // as the caller is now: a refused hello leaves it as it was, or no one on the network
		t.mu.Lock()
		old, seen := t.conns[root]
		t.mu.Unlock()
		if seen && old.person != person {
			t.change(old.person, func() { delete(t.conns, root) })
		}
		if person == "" {
			return res, err
		}
		phone := device != "" && t.Phone != nil && t.Phone(device)
		t.change(person, func() {
			if cur, ok := t.conns[root]; ok {
				cur.phone = phone
				return
			}
			t.conns[root] = &conn{person: person, phone: phone}
		})
		t.mu.Lock()
		hooked := t.hooked[root]
		t.hooked[root] = true
		t.mu.Unlock()
		if !hooked {
			root.OnClose(func() { t.drop(root) })
		}
		return res, err
	}
}

// daemonClients is the start of the client name every daemon's own hello gives (a runner's link, a master's ask of another): a
// machine's daemon on its device token is no person with the app open.
const daemonClients = "handlined"

// personOf is the person a connection is of and its paired device's id ("" on the local socket); "" when it is no one's: an agent, a
// stranger, a machine's daemon, or hl, which comes and goes with each command and is no app held open.
func personOf(c *rpc.Conn) (person, device string) {
	if c.Typed() || strings.HasPrefix(c.HelloClient(), daemonClients) {
		return "", ""
	}
	switch {
	case c.Caller.Kind == "device":
		device, _ = c.Caller.Info["device"].(string)
		return c.Caller.Person, device
	case c.Caller.Kind == "person" && c.Server().Transport == "local":
		return c.Caller.Key, ""
	}
	return "", ""
}

func (t *Tracker) drop(root *rpc.Conn) {
	t.mu.Lock()
	c, ok := t.conns[root]
	delete(t.hooked, root)
	t.mu.Unlock()
	if ok {
		t.change(c.person, func() { delete(t.conns, root) })
	}
}

// Register adds presence.office.
func (t *Tracker) Register(s *rpc.Server) {
	s.Register("presence.office", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.office})
}

func (t *Tracker) office(c *rpc.Conn, p map[string]any) (any, error) {
	office := ""
	v, given := p["workspace"]
	if !given {
		return nil, rpc.BadRequestError("workspace is needed: a workspace key, such as w1, or null for none", "workspace", rpc.InvalidParams)
	}
	if v != nil {
		key, _ := v.(string)
		k, id, ok := actor.Parse(key)
		if !ok || k != actor.Workspace {
			return nil, rpc.BadRequestError("workspace is a workspace key, such as w1, or null", "workspace", rpc.InvalidParams)
		}
		_, found, err := team.WorkspaceMachine(c.Server().DB, id)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, rpc.NotFoundError("no workspace " + key)
		}
		office = key
	}
	root := c.Root()
	t.mu.Lock()
	cur, ok := t.conns[root]
	t.mu.Unlock()
	if !ok {
		return nil, rpc.Refused("only a person's app reports the office it has open", "role", "")
	}
	t.change(cur.person, func() {
		t.order++
		cur.office, cur.reported = office, t.order
	})
	return map[string]any{"accepted": true, "said": "office told"}, nil
}
