package webtab

import (
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// An agent on a runner drives its web tab through the master: the runner serves the agent an endpoint of its own (RunnerDoor), and for
// the page's socket dials the master's door with the token of the endpoint the master gave, which ForRunner turns into the page here.

// PageRefused is why a runner's dial for a page is refused, with the HTTP status that says it.
type PageRefused struct {
	Status int
	Msg    string
}

func (e *PageRefused) Error() string { return e.Msg }

// ForRunner is the endpoint on this machine of the page whose endpoint token is token, for the runner node: only a tab whose user runs on
// that node, over a link that can carry pages, and is given it in full (not still being given, nor its app away).
func (t *Tabs) ForRunner(token, node string) (string, error) {
	if node == "" || !tokenPath.MatchString("/"+token) {
		return "", &PageRefused{http.StatusNotFound, "no such page"}
	}
	t.mu.Lock()
	var tab Tab
	found := false
	for _, cur := range t.tabs {
		i := strings.LastIndexByte(cur.endpoint, '/')
		if i >= 0 && subtle.ConstantTimeCompare([]byte(cur.endpoint[i+1:]), []byte(token)) == 1 {
			tab, found = cur, true
			break
		}
	}
	user, pending := t.users[tab.ID], t.pending[tab.ID]
	t.mu.Unlock()
	switch {
	case !found:
		return "", &PageRefused{http.StatusNotFound, "no such page"}
	case tab.away:
		return "", &PageRefused{http.StatusServiceUnavailable, tab.Machine + " does not answer"}
	}
	if user == "" || pending {
		return "", &PageRefused{http.StatusForbidden, "the page is not given to an agent of that runner"}
	}
	if on, relayed := t.runsOn(user); on != node || relayed {
		return "", &PageRefused{http.StatusForbidden, "the page is not given to an agent of that runner"}
	}
	return tab.endpoint, nil
}

// pageWait bounds the read of a page endpoint's list and the dial of its socket.
const pageWait = 10 * time.Second

// DialPage is the socket of the one page served at endpoint, an endpoint on this machine (the app's own, or a door's).
func DialPage(endpoint string) (*websocket.Conn, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, endpoint+"/json/list", nil)
	if err != nil {
		return nil, errors.New("the page's endpoint is no address")
	}
	resp, err := (&http.Client{Timeout: pageWait}).Do(req)
	if err != nil {
		return nil, errors.New("the page's endpoint does not answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, refusedBy(resp)
	}
	var list []struct {
		Type string `json:"type"`
		WS   string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, errors.New("the page's endpoint answered no list")
	}
	for _, p := range list {
		if p.Type == "page" && p.WS != "" {
			ws, r, err := (&websocket.Dialer{HandshakeTimeout: pageWait}).Dial(p.WS, nil)
			if r != nil {
				defer r.Body.Close()
			}
			switch {
			case err == nil:
				return ws, nil
			case r != nil && r.StatusCode != http.StatusSwitchingProtocols:
				return nil, refusedBy(r)
			}
			return nil, errors.New("the page's socket could not be opened")
		}
	}
	return nil, &PageRefused{http.StatusNotFound, "the endpoint serves no page"}
}

// joining readies a and b to be joined: it lifts their read limits, and is the close of both, once, each told it goes away.
func joining(a, b *websocket.Conn) func() {
	a.SetReadLimit(256 << 20)
	b.SetReadLimit(256 << 20)
	var once sync.Once
	return func() {
		once.Do(func() {
			for _, c := range []*websocket.Conn{a, b} {
				_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, ""), time.Now().Add(time.Second))
				c.Close()
			}
		})
	}
}

// refusedBy is an endpoint's refusal, as its JSON error says it.
func refusedBy(resp *http.Response) error {
	var e struct{ Error string }
	_ = json.NewDecoder(resp.Body).Decode(&e)
	return &PageRefused{resp.StatusCode, cmp.Or(e.Error, "the page's endpoint refused: "+resp.Status)}
}

// Join copies each text message between a and b until either ends, then closes both; in is told the size of each from a, out of each
// to it; a nil one counts nothing.
func Join(a, b *websocket.Conn, in, out func(n int)) {
	if in == nil {
		in = func(int) {}
	}
	if out == nil {
		out = func(int) {}
	}
	closeBoth := joining(a, b)
	defer closeBoth()
	go func() {
		defer closeBoth()
		pump(b, a, out)
	}()
	pump(a, b, in)
}
