// Package webtab keeps the desktop app's web tabs an agent can drive (webtab.set, webtab.drop): each tab's address, its title and the
// endpoint the app serves its page on. They are kept in memory only: the endpoint carries the page's token, so it goes in no log,
// event or database row. A tab lasts while the connection that told it does.
package webtab

import (
	"cmp"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// Tab is one web tab as the app told it.
type Tab struct {
	ID, URL, Title string
	Bar            *Bar // nil: an app that does not say
	endpoint       string
	conn           *rpc.Conn
}

// Bar is what a browser's bar shows of the tab's page: whether its history goes back or forward, and whether it loads now.
type Bar struct{ CanBack, CanForward, Loading bool }

// barOf is webtab.set's bar, nil unless it says all of it.
func barOf(p map[string]any) *Bar {
	back, ok1 := p["can_back"].(bool)
	forward, ok2 := p["can_forward"].(bool)
	loading, ok3 := p["loading"].(bool)
	if !ok1 || !ok2 || !ok3 {
		return nil
	}
	return &Bar{CanBack: back, CanForward: forward, Loading: loading}
}

func (b *Bar) equal(o *Bar) bool {
	if b == nil || o == nil {
		return b == o
	}
	return *b == *o
}

// Endpoint is the tab's DevTools endpoint, with its token.
func (t Tab) Endpoint() string { return t.endpoint }

// Tabs are the web tabs told now, and the agents that use them.
type Tabs struct {
	Hooks Hooks
	// Wait is how long an agent's open or use waits on the app; 0 is DefaultWait.
	Wait time.Duration

	mu      sync.Mutex
	tabs    map[string]Tab
	seen    map[*rpc.Conn]bool // the connections whose close drops their tabs
	host    *rpc.Conn          // the app's connection that opens and closes tabs (webtab.serve)
	users   map[string]string  // tab -> the agent that uses it
	byAgent map[string]string  // tab -> the agent it was opened for
	pending map[string]bool    // the tabs given to their agent but not yet new and emptied: no endpoint of theirs is answered
	taken   map[string]bool    // the tabs a person took from the agent using them, until Continue (webtab.held)
	shut    map[string]bool    // the agents whose web tab the person closed, until they open or pick one, or let go
	outbox  []notice           // what the app is yet to be told, in order
	sending bool
	watches map[string]*watch  // agent -> the watch of the tab it uses
	holders map[string]string  // tab -> who took it last (Holder), told again to a window that comes back while it is taken
	waiting map[string]waiting // a webtab_open's open -> the webtab.open that waits for its tab
	opening map[string]bool    // the agents whose webtab.open waits
	opens   int
	changed chan struct{} // closed and made anew on each set
}

type notice struct {
	to   *rpc.Conn
	body []byte
}

type waiting struct {
	agent string
	got   chan string
}

// New is an empty set of tabs.
func New() *Tabs {
	return &Tabs{tabs: map[string]Tab{}, seen: map[*rpc.Conn]bool{}, users: map[string]string{}, byAgent: map[string]string{}, pending: map[string]bool{}, taken: map[string]bool{}, shut: map[string]bool{},
		watches: map[string]*watch{}, holders: map[string]string{}, waiting: map[string]waiting{}, opening: map[string]bool{}, changed: make(chan struct{})}
}

// tokenPath is the endpoint's path: the token the app made, 32 bytes in hex.
var tokenPath = regexp.MustCompile(`^/[0-9a-f]{64}$`)

// Register adds webtab.set and webtab.drop. Neither keeps its reply nor leaves an event: the params hold the token.
func (t *Tabs) Register(s *rpc.Server) {
	s.Register("webtab.set", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.set})
	s.Register("webtab.drop", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.drop})
	t.registerAgents(s)
}

func bad(msg, field string) error { return rpc.BadRequestError(msg, field, rpc.InvalidParams) }

// loopback says whether the endpoint is the app's: http on 127.0.0.1, a port, and a token path. Nothing of it goes in an error.
func loopback(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(u.Port())
	return err == nil && port > 0 && port < 65536 && u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.User == nil &&
		u.RawPath == "" && !strings.ContainsAny(endpoint, "?#") && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && tokenPath.MatchString(u.Path)
}

// local refuses a call from the network: an endpoint on 127.0.0.1 is a port of this machine, so only this machine's app tells one.
func (t *Tabs) local(c *rpc.Conn) error {
	if c.Server().Transport != "local" {
		machine := "its own machine"
		if t.Hooks.Machine != nil {
			machine = cmp.Or(t.Hooks.Machine(), machine)
		}
		return rpc.Refused("web tabs are told by the app on "+machine+" only", "role", "")
	}
	return nil
}

func (t *Tabs) set(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	id, _ := p["tab"].(string)
	if id == "" {
		return nil, bad("tab is the web tab's id", "tab")
	}
	address, _ := p["url"].(string)
	title, _ := p["title"].(string)
	endpoint, _ := p["endpoint"].(string)
	if !loopback(endpoint) {
		return nil, bad("endpoint is http://127.0.0.1:<port>/<token>", "endpoint")
	}
	openID, _ := p["open"].(string)
	conn := c.Root()
	t.mu.Lock()
	was := t.tabs[id]
	bar := barOf(p)
	t.tabs[id] = Tab{ID: id, URL: address, Title: title, Bar: bar, endpoint: endpoint, conn: conn}
	moved := ""
	if was.URL != address || was.Title != title || !was.Bar.equal(bar) {
		moved = t.users[id]
	}
	first := !t.seen[conn]
	t.seen[conn] = true
	w, asked := t.waiting[openID]
	if asked {
		delete(t.waiting, openID)
		w.got <- id
	}
	t.broadcast()
	t.mu.Unlock()
	if openID != "" && !asked { // opened for an ask that gave up: nobody will use it
		t.tell("webtab_close", map[string]any{"tab": id})
	}
	if first {
		conn.OnClose(func() { t.dropConn(conn) })
	}
	t.changedAgent(moved)
	return map[string]any{"accepted": true, "said": "web tab told"}, nil
}

func (t *Tabs) drop(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	id, _ := p["tab"].(string)
	if id == "" {
		return nil, bad("tab is the web tab's id", "tab")
	}
	closed, _ := p["closed"].(bool)
	t.mu.Lock()
	user := t.forget(id)
	if closed && user != "" {
		t.shut[user] = true
	}
	t.mu.Unlock()
	t.left(user)
	return map[string]any{"accepted": true, "said": "web tab dropped"}, nil
}

// forget takes tab id out, with its user and opener, and wakes who waits on it; under mu. It says the agent that used it.
func (t *Tabs) forget(id string) string {
	user := t.users[id]
	delete(t.tabs, id)
	delete(t.users, id)
	delete(t.byAgent, id)
	delete(t.pending, id)
	delete(t.taken, id)
	t.broadcast()
	return user
}

func (t *Tabs) dropConn(conn *rpc.Conn) {
	t.mu.Lock()
	delete(t.seen, conn)
	var users []string
	for id, tab := range t.tabs {
		if tab.conn == conn {
			users = append(users, t.forget(id))
		}
	}
	t.mu.Unlock()
	for _, u := range users {
		t.left(u)
	}
}

// List is every tab told now, by id.
func (t *Tabs) List() []Tab {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Tab, 0, len(t.tabs))
	for _, tab := range t.tabs {
		out = append(out, tab)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Get is the tab with that id.
func (t *Tabs) Get(id string) (Tab, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab, ok := t.tabs[id]
	return tab, ok
}
