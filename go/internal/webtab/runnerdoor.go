package webtab

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// RunnerDoor is a runner's endpoint for its agents' web tabs, http://127.0.0.1:<port>/<token>, served as the master's door serves the
// page of an app elsewhere: a request with an Origin or a foreign Host is refused, /json/list shows the agent's page alone, and its socket
// is the master's door dialled (Dial) with the token of the endpoint the master gave. The token is new whenever the master's endpoint is;
// the address goes in no log.
type RunnerDoor struct {
	// Dial opens the master's door to the page whose endpoint token on the master is token.
	Dial func(token string) (*websocket.Conn, error)
	// Page is the address and title of agent's tab now, for /json/list.
	Page func(agent, tab string) (url, title string)

	mu     sync.Mutex
	srv    *http.Server
	port   int
	pages  map[string]*runnerPage // agent -> its page
	closed bool
	joins  int // the sockets joined, which number each one's cut
}

type runnerPage struct {
	tab, master string // the tab and the endpoint the master gave for it
	token       [32]byte
	cuts        map[int]func() // each socket joined to it, closed when the page is no longer served
}

// cut closes p's joined sockets, off the lock: a socket's close may wait on its write.
func (p *runnerPage) cut() {
	for _, c := range p.cuts {
		go c()
	}
}

// Swap is the endpoint here for agent's tab at the master's endpoint master: the same while master is.
func (d *RunnerDoor) Swap(agent, tab, master string) (string, error) {
	if !loopback(master) {
		return "", errors.New("the master gave no endpoint")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", errors.New("the runner is stopping")
	}
	if d.srv == nil {
		ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		d.port, d.pages = ln.Addr().(*net.TCPAddr).Port, map[string]*runnerPage{}
		d.srv = &http.Server{Handler: http.HandlerFunc(d.serve), ReadHeaderTimeout: 10 * time.Second}
		go func() { _ = d.srv.Serve(ln) }()
	}
	p := d.pages[agent]
	if p == nil || p.tab != tab || p.master != master {
		if p != nil {
			p.cut()
		}
		p = &runnerPage{tab: tab, master: master, cuts: map[int]func(){}}
		_, _ = rand.Read(p.token[:])
		d.pages[agent] = p
	}
	return fmt.Sprintf("http://127.0.0.1:%d/%s", d.port, hex.EncodeToString(p.token[:])), nil
}

// Close stops serving, and closes the sockets joined.
func (d *RunnerDoor) Close() {
	d.mu.Lock()
	d.closed = true
	srv := d.srv
	for _, p := range d.pages {
		p.cut()
	}
	d.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// find is the agent whose page the token in hex is, and that page.
func (d *RunnerDoor) find(token string) (string, *runnerPage, bool) {
	raw, err := hex.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return "", nil, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for agent, p := range d.pages {
		if subtle.ConstantTimeCompare(p.token[:], raw) == 1 {
			return agent, p, true
		}
	}
	return "", nil, false
}

// hold counts cut among p's joined sockets until the returned leave; false when p is no longer served.
func (d *RunnerDoor) hold(agent string, p *runnerPage, cut func()) (leave func(), ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.pages[agent] != p {
		return nil, false
	}
	d.joins++
	n := d.joins
	p.cuts[n] = cut
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		delete(p.cuts, n)
	}, true
}

func (d *RunnerDoor) serve(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	port := d.port
	d.mu.Unlock()
	if r.Header.Get("Origin") != "" || r.Host != fmt.Sprintf("127.0.0.1:%d", port) && r.Host != fmt.Sprintf("localhost:%d", port) {
		reply(w, http.StatusForbidden, map[string]any{"error": "refused"})
		return
	}
	m := pagePath.FindStringSubmatch(r.URL.Path)
	var agent string
	var p *runnerPage
	found := m != nil
	if found {
		agent, p, found = d.find(m[1])
	}
	if !found {
		reply(w, http.StatusNotFound, map[string]any{"error": "no such page"})
		return
	}
	base := fmt.Sprintf("127.0.0.1:%d/%s", port, m[1])
	switch m[2] {
	case "/json", "/json/list":
		address, title := "", ""
		if d.Page != nil {
			address, title = d.Page(agent, p.tab)
		}
		reply(w, http.StatusOK, []any{map[string]any{"id": pageTarget, "type": "page", "title": title, "url": address,
			"webSocketDebuggerUrl": "ws://" + base + "/devtools/page/" + pageTarget}})
	case "/json/version":
		reply(w, http.StatusOK, map[string]any{"Browser": "Handline", "Protocol-Version": "1.3"})
	case "/json/activate/" + pageTarget:
		reply(w, http.StatusOK, "Target activated")
	case "/devtools/page/" + pageTarget:
		d.join(w, r, agent, p)
	default:
		reply(w, http.StatusNotFound, map[string]any{"error": "not served"})
	}
}

// join dials the master's door for p's page and joins that socket to the agent's.
func (d *RunnerDoor) join(w http.ResponseWriter, r *http.Request, agent string, p *runnerPage) {
	if !websocket.IsWebSocketUpgrade(r) {
		reply(w, http.StatusBadRequest, map[string]any{"error": "a WebSocket"})
		return
	}
	master, err := d.Dial(p.master[strings.LastIndexByte(p.master, '/')+1:])
	if err != nil {
		status := http.StatusBadGateway
		var refused *PageRefused
		if errors.As(err, &refused) {
			status = refused.Status
		}
		reply(w, status, map[string]any{"error": err.Error()})
		return
	}
	ws, err := pageUpgrader.Upgrade(w, r, nil)
	if err != nil {
		master.Close()
		return
	}
	cut := func() { ws.Close(); master.Close() }
	leave, ok := d.hold(agent, p, cut)
	if !ok {
		cut()
		return
	}
	defer leave()
	Join(ws, master, nil, nil)
}
