package webtab

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakePage is an app's page endpoint on a real loopback port: any token lists one page, and each socket to it is put on conns.
type fakePage struct {
	srv   *httptest.Server
	conns chan *websocket.Conn
}

func newFakePage(t *testing.T) *fakePage {
	f := &fakePage{conns: make(chan *websocket.Conn, 4)}
	up := websocket.Upgrader{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if base, ok := strings.CutSuffix(r.URL.Path, "/json/list"); ok {
			_ = json.NewEncoder(w).Encode([]any{map[string]any{"id": "p", "type": "page", "webSocketDebuggerUrl": "ws://" + r.Host + base + "/devtools/page/p"}})
			return
		}
		if ws, err := up.Upgrade(w, r, nil); err == nil {
			f.conns <- ws
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakePage) endpoint(tok string) string { return f.srv.URL + "/" + tok }

func hexToken(b string) string { return strings.Repeat(b, 32) }

// tellAt is the app's webtab.set of tab served at endpoint, with extra params.
func tellAt(t *testing.T, app *peer, tab, endpoint, extra string) map[string]any {
	t.Helper()
	return app.call("webtab.set", fmt.Sprintf(`"tab":%q,"url":"http://localhost:3000/","title":"Dev","endpoint":%q%s,"request_id":"%s-%s"`,
		tab, endpoint, extra, tab, endpoint[len(endpoint)-6:]))
}

// onRunner makes ann an agent of runner n1, linked over a direct door or the relay.
func (c *cluster) onRunner(direct *bool) {
	c.tabs.Hooks.Runner = func(agent string) (string, bool) {
		if agent == c.ann {
			return "n1", *direct
		}
		return "", false
	}
}

// openAt is ann's webtab.open answered by the app at the fake page, which serves the tab under first and then, given to ann, under
// given: the open's answer and the app's ask.
func (c *cluster) openAt(a, app *peer, f *fakePage, tab, first, given string) (map[string]any, map[string]any) {
	c.t.Helper()
	opened := make(chan map[string]any, 1)
	go func() { opened <- a.call("webtab.open", `"url":"http://localhost:3000/","request_id":"o-`+tab+`"`) }()
	ask := app.notice("webtab_open")
	result(c.t, tellAt(c.t, app, tab, f.endpoint(first), fmt.Sprintf(`,"open":%q`, ask["open"])))
	app.notice("webtab_user")
	result(c.t, tellAt(c.t, app, tab, f.endpoint(given), ""))
	return result(c.t, <-opened), ask
}

// An agent on a runner linked over a direct door is given a web tab where the person is, its localhost the runner's; over the relay it is
// given none, and uses its own browser.
func TestAnAgentOnARunnerIsGivenAWebTab(t *testing.T) {
	c := newCluster(t)
	direct := true
	c.onRunner(&direct)
	f := newFakePage(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"used":1000,"request_id":"m1"`))
	got, ask := c.openAt(a, mini, f, "t1", hexToken("1a"), hexToken("1b"))
	if ask["node"] != "n1" || got["tab"] != "t1" || got["endpoint"] != f.endpoint(hexToken("1b")) || got["machine"] != "Mac mini" {
		t.Fatalf("ask %v, answer %v", ask, got)
	}
	result(t, a.call("webtab.release", `"request_id":"r1"`))
	direct = false
	for _, call := range []string{`"webtab.open"`, `"webtab.use"`} {
		params := `"request_id":"x"`
		if call == `"webtab.use"` {
			params = `"tab":"t1","request_id":"y"`
		}
		if got := a.call(strings.Trim(call, `"`), params); !strings.Contains(errText(got), "relay") {
			t.Errorf("%s over the relay: %v", call, got)
		}
	}
}

// A runner's dial reaches only the page of a tab given to an agent of its own, by the token of the endpoint the agent was given now.
func TestARunnerReachesOnlyItsOwnAgentsPage(t *testing.T) {
	c := newCluster(t)
	direct := true
	c.onRunner(&direct)
	f := newFakePage(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	c.openAt(a, mini, f, "t1", hexToken("1a"), hexToken("1b"))
	result(t, tellAt(t, mini, "t2", f.endpoint(hexToken("2a")), ""))
	if endpoint, err := c.tabs.ForRunner(hexToken("1b"), "n1"); err != nil || endpoint != f.endpoint(hexToken("1b")) {
		t.Fatalf("its own agent's page: %q %v", endpoint, err)
	}
	for name, tc := range map[string]struct {
		token, node string
		status      int
	}{
		"another runner":       {hexToken("1b"), "n2", http.StatusForbidden},
		"a tab nobody uses":    {hexToken("2a"), "n1", http.StatusForbidden},
		"the token before":     {hexToken("1a"), "n1", http.StatusNotFound},
		"a token that is none": {"zz", "n1", http.StatusNotFound},
		"no runner":            {hexToken("1b"), "", http.StatusNotFound},
	} {
		var refused *PageRefused
		if _, err := c.tabs.ForRunner(tc.token, tc.node); !errors.As(err, &refused) || refused.Status != tc.status {
			t.Errorf("%s: %v", name, err)
		}
	}
	direct = false
	if _, err := c.tabs.ForRunner(hexToken("1b"), "n1"); err == nil {
		t.Error("a runner linked over the relay reached the page")
	}
}

// masterDoor is the master's /webtab?page= for runner n1, as the daemon serves it: the sockets it accepted are put on conns.
func masterDoor(t *testing.T, tabs *Tabs) (*httptest.Server, chan *websocket.Conn) {
	conns := make(chan *websocket.Conn, 4)
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		endpoint, err := tabs.ForRunner(r.URL.Query().Get("page"), "n1")
		var page *websocket.Conn
		if err == nil {
			page, err = DialPage(endpoint)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			page.Close()
			return
		}
		conns <- ws
		Join(ws, page, nil, nil)
	}))
	t.Cleanup(srv.Close)
	return srv, conns
}

func dialWS(url string) (*websocket.Conn, int, error) {
	ws, resp, err := websocket.DefaultDialer.Dial(url, nil)
	status := 0
	if resp != nil {
		status = resp.StatusCode
		resp.Body.Close()
	}
	return ws, status, err
}

// The runner serves its agent's page on its own loopback and joins its socket to the master's door; the runner's link lost, both the
// agent's socket and the app's page socket end, and a socket asked while the master cannot be reached is refused.
func TestTheRunnersDoorJoinsThePageThroughTheMaster(t *testing.T) {
	c := newCluster(t)
	direct := true
	c.onRunner(&direct)
	f := newFakePage(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	got, _ := c.openAt(a, mini, f, "t1", hexToken("1a"), hexToken("1b"))
	door, accepted := masterDoor(t, c.tabs)
	var mu sync.Mutex
	lost := false
	rd := &RunnerDoor{
		Dial: func(tok string) (*websocket.Conn, error) {
			mu.Lock()
			defer mu.Unlock()
			if lost {
				return nil, errors.New("the main computer cannot be reached now")
			}
			ws, _, err := dialWS("ws" + strings.TrimPrefix(door.URL, "http") + "/webtab?page=" + tok)
			return ws, err
		},
		Page: func(agent, tab string) (string, string) {
			if agent == c.ann && tab == "t1" {
				return "http://localhost:3000/", "Dev"
			}
			return "", ""
		},
	}
	t.Cleanup(rd.Close)
	here, err := rd.Swap(c.ann, "t1", got["endpoint"].(string))
	if err != nil || !loopback(here) || here == got["endpoint"] {
		t.Fatalf("swap: %q %v", here, err)
	}
	if again, _ := rd.Swap(c.ann, "t1", got["endpoint"].(string)); again != here {
		t.Fatalf("the same page has another endpoint: %q %q", again, here)
	}
	if status, _ := get(t, here, "/json/list", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }); status != http.StatusForbidden {
		t.Errorf("an Origin: %d", status)
	}
	status, body := get(t, here, "/json/list", nil)
	wsURL := "ws://" + strings.TrimPrefix(here, "http://") + "/devtools/page/page"
	if status != 200 || !strings.Contains(body, wsURL) || !strings.Contains(body, "http://localhost:3000/") {
		t.Fatalf("list: %d %s", status, body)
	}
	agentWS, _, err := dialWS(wsURL)
	if err != nil {
		t.Fatal(err)
	}
	page, runnerWS := <-f.conns, <-accepted
	if err := agentWS.WriteMessage(websocket.TextMessage, []byte(`{"id":1}`)); err != nil {
		t.Fatal(err)
	}
	if _, m, err := page.ReadMessage(); err != nil || string(m) != `{"id":1}` {
		t.Fatalf("to the page: %s %v", m, err)
	}
	if err := page.WriteMessage(websocket.TextMessage, []byte(`{"id":1,"result":{}}`)); err != nil {
		t.Fatal(err)
	}
	if _, m, err := agentWS.ReadMessage(); err != nil || string(m) != `{"id":1,"result":{}}` {
		t.Fatalf("to the agent: %s %v", m, err)
	}
	mu.Lock()
	lost = true
	mu.Unlock()
	runnerWS.UnderlyingConn().Close() // the runner's link to the master drops
	for name, ws := range map[string]*websocket.Conn{"the agent's": agentWS, "the app's page": page} {
		_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, _, err := ws.ReadMessage(); err == nil {
			t.Errorf("%s socket outlived the runner's link", name)
		}
	}
	if _, status, err := dialWS(wsURL); err == nil || status != http.StatusBadGateway {
		t.Fatalf("a socket while the master cannot be reached: %d %v", status, err)
	}
}

// The runner's door closes a joined socket when the agent's page there changes, and every one when it closes; it gives no endpoint after.
func TestTheRunnersDoorCutsItsSocketsWhenThePageChangesOrItCloses(t *testing.T) {
	f := newFakePage(t)
	rd := &RunnerDoor{Dial: func(tok string) (*websocket.Conn, error) {
		ws, _, err := dialWS("ws" + strings.TrimPrefix(f.endpoint(tok), "http") + "/devtools/page/p")
		return ws, err
	}}
	t.Cleanup(rd.Close)
	joined := func(here string) *websocket.Conn {
		t.Helper()
		ws, _, err := dialWS("ws" + strings.TrimPrefix(here, "http") + "/devtools/page/page")
		if err != nil {
			t.Fatal(err)
		}
		<-f.conns
		return ws
	}
	ended := func(name string, ws *websocket.Conn) {
		t.Helper()
		_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, _, err := ws.ReadMessage(); err == nil {
			t.Errorf("%s: the socket outlived it", name)
		}
	}
	first, _ := rd.Swap("ann", "t1", "http://127.0.0.1:4100/"+hexToken("1a"))
	ws := joined(first)
	second, _ := rd.Swap("ann", "t1", "http://127.0.0.1:4100/"+hexToken("1b"))
	ended("a new page", ws)
	if status, _ := get(t, first, "/json/version", nil); status != http.StatusNotFound || second == first {
		t.Errorf("the page before is still served: %d", status)
	}
	ws = joined(second)
	rd.Close()
	ended("the door's close", ws)
	if _, err := rd.Swap("ann", "t1", "http://127.0.0.1:4100/"+hexToken("1c")); err == nil {
		t.Error("an endpoint after the close")
	}
}
