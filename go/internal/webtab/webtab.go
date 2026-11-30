// Package webtab keeps the desktop app's web tabs an agent can drive (webtab.set, webtab.drop): each tab's address, its title and the
// endpoint the app serves its page on. They are kept in memory only: the endpoint carries the page's token, so it goes in no log,
// event or database row. A tab lasts while the connection that told it does.
package webtab

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/handline/handline/go/protocol/rpc"
)

// Tab is one web tab as the app told it.
type Tab struct {
	ID, URL, Title string
	endpoint       string
	conn           *rpc.Conn
}

// Endpoint is the tab's DevTools endpoint, with its token.
func (t Tab) Endpoint() string { return t.endpoint }

// Tabs are the web tabs told now.
type Tabs struct {
	mu   sync.Mutex
	tabs map[string]Tab
	seen map[*rpc.Conn]bool // the connections whose close drops their tabs
}

// New is an empty set of tabs.
func New() *Tabs { return &Tabs{tabs: map[string]Tab{}, seen: map[*rpc.Conn]bool{}} }

// tokenPath is the endpoint's path: the token the app made, 32 bytes in hex.
var tokenPath = regexp.MustCompile(`^/[0-9a-f]{64}$`)

// Register adds webtab.set and webtab.drop. Neither keeps its reply nor leaves an event: the params hold the token.
func (t *Tabs) Register(s *rpc.Server) {
	s.Register("webtab.set", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.set})
	s.Register("webtab.drop", rpc.Method{Unkept: true, OwnEvent: true, Handler: t.drop})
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
func local(c *rpc.Conn) error {
	if c.Server().Transport != "local" {
		return rpc.Refused("web tabs are told by the app on this machine only", "role", "")
	}
	return nil
}

func (t *Tabs) set(c *rpc.Conn, p map[string]any) (any, error) {
	if err := local(c); err != nil {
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
	conn := c.Root()
	t.mu.Lock()
	t.tabs[id] = Tab{ID: id, URL: address, Title: title, endpoint: endpoint, conn: conn}
	first := !t.seen[conn]
	t.seen[conn] = true
	t.mu.Unlock()
	if first {
		conn.OnClose(func() { t.dropConn(conn) })
	}
	return map[string]any{"accepted": true, "said": "web tab told"}, nil
}

func (t *Tabs) drop(c *rpc.Conn, p map[string]any) (any, error) {
	if err := local(c); err != nil {
		return nil, err
	}
	id, _ := p["tab"].(string)
	if id == "" {
		return nil, bad("tab is the web tab's id", "tab")
	}
	t.mu.Lock()
	delete(t.tabs, id)
	t.mu.Unlock()
	return map[string]any{"accepted": true, "said": "web tab dropped"}, nil
}

func (t *Tabs) dropConn(conn *rpc.Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.seen, conn)
	for id, tab := range t.tabs {
		if tab.conn == conn {
			delete(t.tabs, id)
		}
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
