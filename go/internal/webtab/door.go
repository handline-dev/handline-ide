package webtab

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/protocol/rpc"
)

// DefaultBackWait is how long the page's door waits for the app on another machine to dial back.
const DefaultBackWait = 10 * time.Second

// door is this machine's endpoint for the page of each tab on another machine, http://127.0.0.1:<port>/<token>, served as the app serves
// its own (apps/electron/src/web-endpoint.ts): a request with an Origin or a foreign Host is refused, /json/list shows that page alone,
// and its one WebSocket at a time is joined to the app, which is asked to dial the daemon's door back (webtab_dial). The token is new
// whenever the app's own endpoint is, which it makes new for each user; the address goes in no log, event or row.
type door struct {
	mu    sync.Mutex
	ln    net.Listener
	port  int
	pages map[string]*doorPage // tab -> its page
	backs map[string]*Back     // a dial's id -> the page socket waiting for it
}

type doorPage struct {
	remote string   // the app's endpoint the token stands for
	token  [32]byte //
	busy   bool     // a socket is joined, or being joined
	cut    func()   // closes the joined sockets; nil for none
}

// Back is the socket of a page waiting for its app to dial back: the door's handler hands it the app's WebSocket (Deliver).
type Back struct {
	app  string
	got  chan *websocket.Conn
	done chan struct{}
}

// Deliver gives the app's back-dial (nil when its upgrade failed) to the page waiting for it, and returns once the two are no longer joined.
func (b *Back) Deliver(ws *websocket.Conn) {
	b.got <- ws
	if ws != nil {
		<-b.done
	}
}

// doorFor is, under Tabs.mu, the endpoint the daemon serves for the page of tab id at the app's own endpoint remote: the same while remote is.
func (t *Tabs) doorFor(id, remote string) (string, error) {
	d := &t.door
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ln == nil {
		ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		d.ln, d.port = ln, ln.Addr().(*net.TCPAddr).Port
		d.pages, d.backs = map[string]*doorPage{}, map[string]*Back{}
		go func() {
			_ = (&http.Server{Handler: http.HandlerFunc(t.servePage), ReadHeaderTimeout: 10 * time.Second}).Serve(ln)
		}()
	}
	p := d.pages[id]
	if p == nil || p.remote != remote {
		if p != nil && p.cut != nil {
			go p.cut() // a socket's close may wait on its write: never under the locks
		}
		p = &doorPage{remote: remote}
		_, _ = rand.Read(p.token[:])
		d.pages[id] = p
	}
	return fmt.Sprintf("http://127.0.0.1:%d/%s", d.port, hex.EncodeToString(p.token[:])), nil
}

// drop stops serving tab id's page; cut ends its socket, the page still served (its app gone, for now).
func (d *door) drop(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p := d.pages[id]; p != nil {
		if p.cut != nil {
			go p.cut()
		}
		delete(d.pages, id)
	}
}

func (d *door) cut(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p := d.pages[id]; p != nil && p.cut != nil {
		go p.cut()
	}
}

// find is the tab whose page the token in hex is, and that page.
func (d *door) find(token string) (string, *doorPage, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return byToken(d.pages, token, func(p *doorPage) []byte { return p.token[:] })
}

// byToken is the key and page of pages whose token is token in hex, compared in constant time.
func byToken[P any](pages map[string]P, token string, of func(P) []byte) (string, P, bool) {
	var none P
	raw, err := hex.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return "", none, false
	}
	for k, p := range pages {
		if subtle.ConstantTimeCompare(of(p), raw) == 1 {
			return k, p, true
		}
	}
	return "", none, false
}

// take marks p's socket busy, false when one is already; give frees it; joined says how to cut it, false when p is no longer served.
func (d *door) take(p *doorPage) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p.busy {
		return false
	}
	p.busy = true
	return true
}

func (d *door) give(p *doorPage) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p.busy, p.cut = false, nil
}

func (d *door) joined(id string, p *doorPage, cut func()) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pages[id] != p {
		return false
	}
	p.cut = cut
	return true
}

func (d *door) addBack(app string) (string, *Back) {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	id := hex.EncodeToString(raw[:])
	b := &Back{app: app, got: make(chan *websocket.Conn, 1), done: make(chan struct{})}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.backs[id] = b
	return id, b
}

// giveUp stops waiting on id; a back-dial that claimed it first is closed once delivered. true when none had.
func (d *door) giveUp(id string, b *Back) bool {
	d.mu.Lock()
	_, waiting := d.backs[id]
	delete(d.backs, id)
	d.mu.Unlock()
	if waiting {
		return true
	}
	if ws := <-b.got; ws != nil {
		ws.Close()
	}
	close(b.done)
	return false
}

// Claim takes the page socket waiting on id for a back-dial of the app on device; found says whether one waits on id at all, and b is nil
// when it waits for another app.
func (t *Tabs) Claim(id, device string) (b *Back, found bool) {
	d := &t.door
	d.mu.Lock()
	defer d.mu.Unlock()
	b, found = d.backs[id]
	if !found || b.app != "device:"+device {
		return nil, found
	}
	delete(d.backs, id)
	return b, true
}

// log writes one line through Hooks.Log, when it is set.
func (t *Tabs) log(format string, args ...any) {
	if t.Hooks.Log != nil {
		t.Hooks.Log(format, args...)
	}
}

func (t *Tabs) backWait() time.Duration {
	if t.BackWait > 0 {
		return t.BackWait
	}
	return DefaultBackWait
}

// pagePath is a page's path: its token, then what is asked of it.
var pagePath = regexp.MustCompile(`^/([0-9a-f]{64})(/.*)?$`)

// pageTarget is the one target a door's page lists.
const pageTarget = "page"

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (t *Tabs) servePage(w http.ResponseWriter, r *http.Request) {
	t.door.mu.Lock()
	port := t.door.port
	t.door.mu.Unlock()
	if r.Header.Get("Origin") != "" || r.Host != fmt.Sprintf("127.0.0.1:%d", port) && r.Host != fmt.Sprintf("localhost:%d", port) {
		reply(w, http.StatusForbidden, map[string]any{"error": "refused"})
		return
	}
	m := pagePath.FindStringSubmatch(r.URL.Path)
	var id string
	var p *doorPage
	found := m != nil
	if found {
		id, p, found = t.door.find(m[1])
	}
	t.mu.Lock()
	tab, known := t.tabs[id]
	t.mu.Unlock()
	switch {
	case !found || !known:
		reply(w, http.StatusNotFound, map[string]any{"error": "no such page"})
		return
	case tab.away:
		reply(w, http.StatusServiceUnavailable, map[string]any{"error": tab.Machine + " does not answer"})
		return
	case !t.appDoorCanServe(tab.conn):
		reply(w, http.StatusForbidden, map[string]any{"error": rpc.SameNetworkOnly})
		return
	}
	base := fmt.Sprintf("127.0.0.1:%d/%s", port, m[1])
	switch m[2] {
	case "/json", "/json/list":
		reply(w, http.StatusOK, []any{map[string]any{"id": pageTarget, "type": "page", "title": tab.Title, "url": tab.URL,
			"webSocketDebuggerUrl": "ws://" + base + "/devtools/page/" + pageTarget}})
	case "/json/version":
		reply(w, http.StatusOK, map[string]any{"Browser": "Handline", "Protocol-Version": "1.3"})
	case "/json/activate/" + pageTarget:
		reply(w, http.StatusOK, "Target activated")
	case "/devtools/page/" + pageTarget:
		t.joinPage(w, r, id, p, tab)
	default:
		reply(w, http.StatusNotFound, map[string]any{"error": "not served"})
	}
}

var pageUpgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" }}

// joinPage asks the tab's app to dial back for its page's socket and joins the two: one socket at a time.
func (t *Tabs) joinPage(w http.ResponseWriter, r *http.Request, id string, p *doorPage, tab Tab) {
	if !websocket.IsWebSocketUpgrade(r) {
		reply(w, http.StatusBadRequest, map[string]any{"error": "a WebSocket"})
		return
	}
	if !t.door.take(p) {
		reply(w, http.StatusConflict, map[string]any{"error": "the page is taken"})
		return
	}
	defer t.door.give(p)
	dial, b := t.door.addBack(tab.app)
	t.tellTab(id, "webtab_dial", map[string]any{"tab": id, "dial": dial})
	timer := time.NewTimer(t.backWait())
	defer timer.Stop()
	var back *websocket.Conn
	select {
	case back = <-b.got:
	case <-r.Context().Done():
		t.door.giveUp(dial, b)
		return
	case <-timer.C:
		if t.door.giveUp(dial, b) {
			t.log("webtab: tab %s: the app on %s did not dial back in %s, so its page does not answer", id, tab.Machine, t.backWait())
			reply(w, http.StatusGatewayTimeout, map[string]any{"error": tab.Machine + " did not answer"})
		}
		return
	}
	defer close(b.done)
	if back == nil {
		t.log("webtab: tab %s: the app on %s dialled back, but its socket could not be opened", id, tab.Machine)
		reply(w, http.StatusBadGateway, map[string]any{"error": tab.Machine + " could not be reached"})
		return
	}
	ws, err := pageUpgrader.Upgrade(w, r, nil)
	if err != nil {
		back.Close()
		return
	}
	closeBoth := joining(ws, back)
	defer closeBoth()
	if !t.door.joined(id, p, closeBoth) {
		return
	}
	in, out := func(int) {}, func(int) {}
	if t.Hooks.Meter != nil {
		in, out = t.Hooks.Meter(strings.TrimPrefix(tab.app, "device:"))
	}
	go func() {
		defer closeBoth()
		pump(back, ws, in)
	}()
	pump(ws, back, out)
}

// pump copies each text message of from to to until either ends, telling counted the size of each.
func pump(from, to *websocket.Conn, counted func(n int)) {
	for {
		kind, m, err := from.ReadMessage()
		if err != nil || kind != websocket.TextMessage || to.WriteMessage(websocket.TextMessage, m) != nil {
			return
		}
		counted(len(m))
	}
}
