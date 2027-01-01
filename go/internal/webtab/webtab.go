// Package webtab keeps the desktop app's web tabs an agent can drive (webtab.set, webtab.drop): each tab's address, its title and the
// endpoint the app serves its page on. They are kept in memory only: the endpoint carries the page's token, so it goes in no log,
// event or database row. A tab lasts while the connection that told it does; one told over the network is kept a while longer for the same
// app coming back (Grace).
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

	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/protocol/rpc"
)

// Tab is one web tab as the app told it.
type Tab struct {
	ID, URL, Title string
	Bar            *Bar // nil: an app that does not say
	// endpoint is what an agent is given: the app's own on this machine, or the daemon's door to the page of an app elsewhere (door.go).
	endpoint string
	// remote is the endpoint the app on another machine told, on that machine's loopback: "" for a tab of this machine's app.
	remote string
	conn   *rpc.Conn
	app    string // the app that told it (appKey): only that app changes it, or has it again once it comes back
	// Machine is the name of the machine the tab is on.
	Machine string
	// away is set when its connection ended: kept Grace for the same app coming back, it takes no command meanwhile.
	away bool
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

// Tabs are the web tabs told now, and the agents that use them.
type Tabs struct {
	Hooks Hooks
	// Wait is how long an agent's open or use waits on the app; 0 is DefaultWait.
	Wait time.Duration

	// Answer is how long an app other than the last one tried has to answer an open before the next is asked; 0 is DefaultAnswer.
	Answer time.Duration
	// Grace is how long the tabs of a network connection that ended wait for their app; 0 is DefaultGrace.
	Grace time.Duration
	// Alive is how long a network connection serving tabs may answer no ping before it counts as gone; 0 is DefaultAlive.
	Alive time.Duration
	// BackWait is how long the page's door waits for its app to dial back; 0 is DefaultBackWait.
	BackWait time.Duration

	mu      sync.Mutex
	tabs    map[string]Tab
	seen    map[*rpc.Conn]bool         // the connections whose close drops their tabs
	hosts   map[*rpc.Conn]*host        // the apps' connections that open and close tabs (webtab.serve)
	served  int                        // the serves counted, which orders apps never used
	users   map[string]string          // tab -> the agent that uses it
	uses    map[string]uint64          // tab -> the number of the assignment its user has it by (TabUse)
	useSeq  uint64                     // the assignments numbered
	nodes   map[string]string          // agent -> the runner it ran on when it was given a tab, "" for this machine
	byAgent map[string]string          // tab -> the agent it was opened for
	pending map[string]bool            // the tabs given to their agent but not yet new and emptied: no endpoint of theirs is answered
	taken   map[string]bool            // the tabs a person took from the agent using them, until Continue (webtab.held)
	shut    map[string]bool            // the agents whose web tab the person closed, until they open or pick one, or let go
	outbox  map[*rpc.Conn]*queue       // what each app is yet to be told, in order
	watches map[string]*watch          // agent -> the watch of the tab it uses
	views   map[string]screenpipe.View // tab -> the size of the holder's view, while the holder has one
	phones  map[*rpc.Conn]*phone       // the devices that said their view without serving tabs (webtab.view)
	holders map[string]string          // tab -> who took it last (Holder), told again to a window that comes back while it is taken
	waiting map[string]waiting         // a webtab_open's open -> the webtab.open that waits for its tab
	opening map[string]bool            // the agents whose webtab.open waits
	opens   int
	stopTab map[string]string // agent -> the tab the owner stopped its use of, for the undo
	moved   map[string]string // agent -> the machine its page moved to by a person's Open here, until its next call is told
	door    door
	changed chan struct{} // closed and made anew on each set
}

// queue is what one app is yet to be told; one goroutine sends while any wait, so an app that does not read holds up no other.
type queue struct {
	items   []notice
	sending bool
}

type notice struct {
	body []byte
	sent chan struct{}
}

type waiting struct {
	asked *rpc.Conn // the app asked: only it answers
	agent string
	got   chan string
}

// New is an empty set of tabs.
func New() *Tabs {
	return &Tabs{tabs: map[string]Tab{}, seen: map[*rpc.Conn]bool{}, users: map[string]string{}, uses: map[string]uint64{}, nodes: map[string]string{}, byAgent: map[string]string{}, pending: map[string]bool{}, taken: map[string]bool{}, shut: map[string]bool{},
		watches: map[string]*watch{}, holders: map[string]string{}, views: map[string]screenpipe.View{}, phones: map[*rpc.Conn]*phone{}, waiting: map[string]waiting{}, opening: map[string]bool{}, hosts: map[*rpc.Conn]*host{},
		outbox: map[*rpc.Conn]*queue{},
		moved:  map[string]string{}, stopTab: map[string]string{}, changed: make(chan struct{})}
}

// tokenPath is the endpoint's path: the token the app made, 32 bytes in hex.
var tokenPath = regexp.MustCompile(`^/[0-9a-f]{64}$`)

// Register adds webtab.set and webtab.drop. Neither keeps its reply nor leaves an event: the params hold the token.
func (t *Tabs) Register(s *rpc.Server) {
	s.Register("webtab.set", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.set})
	s.Register("webtab.drop", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.drop})
	t.registerAgents(s)
}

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

// appKey is the app a connection is: "local" for the one on this machine, else the paired device it came as.
func appKey(c *rpc.Conn) string {
	if c.Server().Transport == "local" {
		return "local"
	}
	dev, _ := c.Caller.Info["device"].(string)
	return "device:" + dev
}

// machineOf is the name of the machine an app's connection is on.
func (t *Tabs) machineOf(c *rpc.Conn) string {
	if c.Server().Transport == "local" {
		return t.master()
	}
	name, _ := c.Caller.Info["name"].(string)
	return cmp.Or(name, "another machine")
}

// master is the name of the machine the daemon runs on.
func (t *Tabs) master() string {
	if t.Hooks.Machine != nil {
		return cmp.Or(t.Hooks.Machine(), "the main computer")
	}
	return "the main computer"
}

func (t *Tabs) appDoorCanServe(c *rpc.Conn) bool {
	return c.Door != rpc.RelayDoor || t.Hooks.RelayPages != nil && t.Hooks.RelayPages()
}

// app admits the local app or an app on another of the owner's devices over a door that can carry pages.
func (t *Tabs) app(c *rpc.Conn) error {
	if c.Caller.Kind == "agent" {
		return rpc.Refused("only the app's window calls this", "role", "")
	}
	if c.Server().Transport == "local" {
		return nil
	}
	if !t.appDoorCanServe(c) {
		return rpc.Refused(rpc.SameNetworkOnly, "relay", "")
	}
	owner := ""
	if t.Hooks.Owner != nil {
		owner = t.Hooks.Owner()
	}
	if dev, _ := c.Caller.Info["device"].(string); c.Caller.Kind != "device" || dev == "" || owner == "" || c.Caller.Person != owner {
		return rpc.Refused("web tabs are served by the owner's own devices only", "role", "")
	}
	return nil
}

// ownTab says whether tab id was told by the app c is, or by none: another app's tab is not c's to change.
func (t *Tabs) ownTab(c *rpc.Conn, id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab, ok := t.tabs[id]
	return !ok || tab.app == appKey(c)
}

func (t *Tabs) set(c *rpc.Conn, p map[string]any) (any, error) {
	if err := t.app(c); err != nil {
		return nil, err
	}
	id, _ := p["tab"].(string)
	if id == "" {
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	}
	address, _ := p["url"].(string)
	title, _ := p["title"].(string)
	endpoint, _ := p["endpoint"].(string)
	if !loopback(endpoint) {
		return nil, rpc.BadParam("endpoint is http://127.0.0.1:<port>/<token>", "endpoint")
	}
	openID, _ := p["open"].(string)
	conn, key := c.Root(), appKey(c)
	if !t.ownTab(c, id) {
		return nil, refusedState("web tab " + id + " is another app's")
	}
	t.mu.Lock()
	was, known := t.tabs[id]
	if known && was.app != key { // told by another app meanwhile
		t.mu.Unlock()
		return nil, refusedState("web tab " + id + " is another app's")
	}
	given, remote := endpoint, ""
	if key != "local" {
		remote = endpoint
		var err error
		if given, err = t.doorFor(id, remote); err != nil {
			t.mu.Unlock()
			return nil, refusedState(t.master() + " could not open a door to the page: " + err.Error())
		}
	}
	bar := barOf(p)
	t.tabs[id] = Tab{ID: id, URL: address, Title: title, Bar: bar, endpoint: given, remote: remote, conn: conn, app: key, Machine: t.machineOf(c)}
	if was.away { // the same app come back has its tab again, and is told whose it is
		t.retellLocked(id)
	}
	// An app back after a drop still shows the user it last heard of; a daemon that restarted or let the tab go knows none.
	if heard, _ := p["user"].(string); heard != "" && heard != t.users[id] && (!was.away || t.users[id] == "") {
		t.tellUserLocked(id, t.users[id])
	}
	moved := ""
	if was.URL != address || was.Title != title || !was.Bar.equal(bar) {
		moved = t.users[id]
	}
	first := !t.seen[conn]
	t.seen[conn] = true
	w, asked := t.waiting[openID]
	asked = asked && w.asked == conn
	if asked {
		delete(t.waiting, openID)
		w.got <- id
	}
	t.broadcast()
	if openID != "" && !asked && !known { // opened for an ask that gave up: nobody will use it
		t.tellToLocked(conn, "webtab_close", map[string]any{"tab": id})
	}
	t.mu.Unlock()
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
		return nil, rpc.BadParam("tab is the web tab's id", "tab")
	}
	closed, _ := p["closed"].(bool)
	if !t.ownTab(c, id) {
		return map[string]any{"accepted": true, "said": "web tab dropped"}, nil
	}
	t.mu.Lock()
	user := t.forget(id)
	if closed && user != "" {
		t.shut[user] = true
	}
	t.mu.Unlock()
	if user != "" && t.Hooks.Gone != nil {
		t.Hooks.Gone(user)
	}
	t.left(user)
	return map[string]any{"accepted": true, "said": "web tab dropped"}, nil
}

// forget takes tab id out, with its user and opener, and wakes who waits on it; under mu. It says the agent that used it.
func (t *Tabs) forget(id string) string {
	user := t.users[id]
	delete(t.tabs, id)
	delete(t.users, id)
	delete(t.uses, id)
	delete(t.byAgent, id)
	delete(t.pending, id)
	delete(t.taken, id)
	delete(t.views, id)
	t.door.drop(id)
	t.broadcast()
	return user
}

// dropConn is the end of an app's connection: its tabs go, at once on this machine's socket; a network connection's are kept away for
// Grace, for the same app coming back (serve), and then go.
func (t *Tabs) dropConn(conn *rpc.Conn) {
	t.mu.Lock()
	delete(t.seen, conn)
	var users []string
	local := conn.Server().Transport == "local"
	for id, tab := range t.tabs {
		switch {
		case tab.conn != conn:
		case local:
			users = append(users, t.forget(id))
		default:
			tab.away = true
			t.tabs[id] = tab
			t.door.cut(id)
		}
	}
	t.broadcast()
	t.mu.Unlock()
	for _, u := range users {
		if u != "" && t.Hooks.Gone != nil {
			t.Hooks.Gone(u)
		}
		t.left(u)
	}
	if !local {
		time.AfterFunc(t.grace(), func() { t.goneAway(conn) })
	}
}

// goneAway lets go of the tabs conn left behind that no app took back meanwhile.
func (t *Tabs) goneAway(conn *rpc.Conn) {
	t.mu.Lock()
	var users []string
	for id, tab := range t.tabs {
		if tab.conn == conn && tab.away {
			users = append(users, t.forget(id))
		}
	}
	t.mu.Unlock()
	for _, u := range users {
		if u != "" && t.Hooks.Gone != nil {
			t.Hooks.Gone(u)
		}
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

// ShownPorts is the ports of the addresses open in a web tab now; known false while no app is connected to tell of its tabs (none
// yet since the daemon started, or it quit), when nothing says that a port is in none.
func (t *Tabs) ShownPorts() (ports []int, known bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, tab := range t.tabs {
		u, err := url.Parse(tab.URL)
		if err != nil {
			continue
		}
		port, err := strconv.Atoi(u.Port())
		switch {
		case err == nil:
		case u.Scheme == "http":
			port = 80
		case u.Scheme == "https":
			port = 443
		default:
			continue
		}
		ports = append(ports, port)
	}
	return ports, len(t.hosts) > 0 || len(t.seen) > 0
}
