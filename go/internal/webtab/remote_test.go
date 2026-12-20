package webtab

import (
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// devices pairs "air" and "studio" as the owner's devices d1 and d3, and "mia" as d2 of the member.
type devices struct{ member string }

func (devices) Know(token string) (bool, error) {
	return token == "air" || token == "studio" || token == "mia", nil
}

func (g devices) Login(token, _ string, _ func()) (string, string, string, func(), bool, error) {
	switch token {
	case "air":
		return "d1", "Air", "", func() {}, true, nil
	case "studio":
		return "d3", "Studio", "", func() {}, true, nil
	case "mia":
		return "d2", "Mia's Mac", g.member, func() {}, true, nil
	}
	return "", "", "", nil, false, nil
}

func (devices) Live(string) bool  { return true }
func (devices) Owner(string) bool { return false }

// cluster is the tabs of a master named Mac mini, with ann an agent on it.
type cluster struct {
	t      *testing.T
	tabs   *Tabs
	d      *sql.DB
	member string
	ann    string
}

func newCluster(t *testing.T) *cluster {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	if _, err := actor.EnsureOwner(d, func() string { return "Owner" }); err != nil {
		t.Fatal(err)
	}
	r, err := d.Exec("INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'member', 0)")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	tabs := New()
	tabs.Hooks.Machine = func() string { return "Mac mini" }
	tabs.Hooks.Owner = func() string { k, _ := actor.Owner(d); return k }
	return &cluster{t: t, tabs: tabs, d: d, member: actor.Key(actor.Person, id), ann: teamtest.Key(t, home, "gp/ann")}
}

func (c *cluster) server(agent, transport string) *rpc.Server {
	s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), transport, func(string, ...any) {})
	s.DB = c.d
	return s
}

// device is the app on the paired device token, through door (rpc.RelayDoor for the relay).
func (c *cluster) device(token, door string) *peer {
	s := c.server("", "network")
	s.Net = devices{c.member}
	c.tabs.Register(s)
	cl, sv := net.Pipe()
	go func() { s.ServeNet(rpc.NewLineTransport(sv), "10.0.0.2", door, func() { sv.Close() }); sv.Close() }()
	return peerOn(c.t, cl, `"client":"t","protocol":1,"token":"`+token+`"`)
}

func (c *cluster) local() *peer { return dialPeer(c.t, c.tabs, c.server("", "local"), "founder") }
func (c *cluster) agent() *peer { return dialPeer(c.t, c.tabs, c.server(c.ann, "local"), "agent") }

// tell is the app's webtab.set of tab at the app's own endpoint on port, with extra params.
func tell(t *testing.T, app *peer, tab string, port int, extra string) map[string]any {
	t.Helper()
	return app.call("webtab.set", fmt.Sprintf(`"tab":%q,"url":"https://example.com/","title":"Example","endpoint":"http://127.0.0.1:%d/%s"%s,"request_id":"%s-%d"`,
		tab, port, token, extra, tab, port))
}

func gate(m map[string]any) any {
	e, _ := m["error"].(map[string]any)
	d, _ := e["data"].(map[string]any)
	return d["gate"]
}

// The app on another of the owner's devices serves tabs over a direct door; the relay, another person's device and an agent are refused,
// and one app does not change another's tab.
func TestOnlyTheOwnersOwnDevicesServeWebTabs(t *testing.T) {
	c := newCluster(t)
	air := c.device("air", "10.0.0.1")
	result(t, air.call("webtab.serve", `"request_id":"s1"`))
	result(t, tell(t, air, "t1", 4100, ""))
	calls := map[string]string{
		"webtab.serve":    `"stop":false`,
		"webtab.set":      `"tab":"t2","url":"https://example.com/","title":"","endpoint":"http://127.0.0.1:4100/` + token + `"`,
		"webtab.drop":     `"tab":"t1"`,
		"webtab.frame":    `"tab":"t1","data":"AAAA","width":1,"height":1`,
		"webtab.passkey":  `"tab":"t1","pending":true`,
		"webtab.held":     `"tab":"t1"`,
		"webtab.continue": `"tab":"t1"`,
		"webtab.here":     `"tab":"t1","agent":"` + c.ann + `"`,
	}
	relay, mia, agent := c.device("air", rpc.RelayDoor), c.device("mia", "10.0.0.1"), c.agent()
	n := 0
	for method, params := range calls {
		for who, p := range map[string]*peer{"the relay": relay, "another person's device": mia, "an agent": agent} {
			n++
			got := p.call(method, fmt.Sprintf(`%s,"request_id":"r%d"`, params, n))
			if gate(got) != "role" && gate(got) != "relay" {
				t.Errorf("%s from %s: %v", method, who, got)
			}
		}
	}
	if len(c.tabs.List()) != 1 {
		t.Fatalf("a refused call changed the tabs: %+v", c.tabs.List())
	}
	studio := c.device("studio", "10.0.0.1")
	if got := tell(t, studio, "t1", 4200, ""); gate(got) != "state" {
		t.Fatalf("another app told the Air's tab: %v", got)
	}
	result(t, studio.call("webtab.drop", `"tab":"t1","request_id":"d1"`))
	if list := c.tabs.List(); len(list) != 1 || list[0].Machine != "Air" {
		t.Fatalf("another app dropped the Air's tab: %+v", list)
	}
}

// open is ann's webtab.open answered by app, which opens the tab: its result.
func (c *cluster) open(a, app *peer, tab string, port int) map[string]any {
	c.t.Helper()
	opened := make(chan map[string]any, 1)
	go func() {
		opened <- a.call("webtab.open", fmt.Sprintf(`"url":"https://example.com/","request_id":"o-%s"`, tab))
	}()
	ask := app.notice("webtab_open")
	result(c.t, tell(c.t, app, tab, port, fmt.Sprintf(`,"open":%q`, ask["open"])))
	if n := app.notice("webtab_user"); n["tab"] != tab || n["agent"] != c.ann {
		c.t.Fatalf("user: %v", n)
	}
	result(c.t, tell(c.t, app, tab, port+1, ""))
	return result(c.t, <-opened)
}

// An agent's page opens in the app the person used last, else this machine's; one that does not answer in time is passed over, and an
// open while the page is on a Mac the person no longer uses opens it where they are and closes the other.
func TestTheAgentsPageOpensWhereThePersonIs(t *testing.T) {
	c := newCluster(t)
	c.tabs.Answer = 50 * time.Millisecond
	mini, air, a := c.local(), c.device("air", "10.0.0.1"), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	result(t, air.call("webtab.serve", `"used":1000,"request_id":"a1"`))
	got := c.open(a, air, "t1", 4100)
	if got["machine"] != "Air" || got["tab"] != "t1" || !strings.HasPrefix(got["endpoint"].(string), "http://127.0.0.1:") ||
		strings.Contains(got["endpoint"].(string), ":4101/") || strings.Contains(got["endpoint"].(string), token) {
		t.Fatalf("open on the Air: %v", got)
	}
	quiet(t, mini, "while the Air was used")
	if again := result(t, a.call("webtab.open", `"request_id":"o2"`)); again["tab"] != "t1" {
		t.Fatalf("an open where the person is opened another: %v", again)
	}
	result(t, mini.call("webtab.serve", `"used":2000,"request_id":"m2"`))
	if moved := c.open(a, mini, "t2", 4200); moved["machine"] != "Mac mini" || moved["tab"] != "t2" {
		t.Fatalf("open after the person moved to the Mac mini: %v", moved)
	}
	if n := air.notice("webtab_user"); n["tab"] != "t1" || n["agent"] != nil {
		t.Fatalf("the Air's tab was not let go of: %v", n)
	}
	if n := air.notice("webtab_close"); n["tab"] != "t1" {
		t.Fatalf("the Air's tab opened for the agent was not closed: %v", n)
	}
	result(t, a.call("webtab.release", `"request_id":"r1"`))
	mini.notice("webtab_user")
	mini.notice("webtab_close")
	result(t, air.call("webtab.serve", `"used":3000,"request_id":"a2"`))
	opened := make(chan map[string]any, 1)
	go func() { opened <- a.call("webtab.open", `"request_id":"o3"`) }()
	late := air.notice("webtab_open") // the Air does not answer in time
	ask := mini.notice("webtab_open")
	result(t, tell(t, mini, "t3", 4300, fmt.Sprintf(`,"open":%q`, ask["open"])))
	mini.notice("webtab_user")
	result(t, tell(t, mini, "t3", 4301, ""))
	if got := result(t, <-opened); got["tab"] != "t3" {
		t.Fatalf("passed over the Air: %v", got)
	}
	result(t, tell(t, air, "t4", 4400, fmt.Sprintf(`,"open":%q`, late["open"])))
	if n := air.notice("webtab_close"); n["tab"] != "t4" {
		t.Fatalf("a tab opened too late is not closed: %v", n)
	}
}

// A connection's end lets go of its own tabs only: this machine's at once, another's after Grace.
func TestOneAppsEndLeavesTheOthersTabs(t *testing.T) {
	c := newCluster(t)
	c.tabs.Grace = 100 * time.Millisecond
	mini, air := c.local(), c.device("air", "10.0.0.1")
	result(t, tell(t, mini, "t1", 4100, ""))
	result(t, tell(t, air, "t2", 4200, ""))
	air.cl.Close()
	time.Sleep(50 * time.Millisecond)
	if len(c.tabs.List()) != 2 {
		t.Fatalf("the Air's tab went before its grace: %+v", c.tabs.List())
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(c.tabs.List()) != 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if list := c.tabs.List(); len(list) != 1 || list[0].ID != "t1" {
		t.Fatalf("after the Air went: %+v", list)
	}
	studio := c.device("studio", "10.0.0.1")
	result(t, tell(t, studio, "t3", 4300, ""))
	mini.cl.Close()
	for len(c.tabs.List()) != 1 || c.tabs.List()[0].ID != "t3" {
		if time.Now().After(deadline) {
			t.Fatalf("after the Mac mini's app went: %+v", c.tabs.List())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// backDoor is the daemon's /webtab for the tabs: X-Device names the device a token would.
func backDoor(t *testing.T, tabs *Tabs) *httptest.Server {
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, found := tabs.Claim(r.URL.Query().Get("back"), r.Header.Get("X-Device"))
		switch {
		case !found:
			http.Error(w, "no page waits", http.StatusNotFound)
			return
		case b == nil:
			http.Error(w, "another device's", http.StatusForbidden)
			return
		}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			b.Deliver(nil)
			return
		}
		b.Deliver(ws)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func dialBack(srv *httptest.Server, id, device string) (*websocket.Conn, int, error) {
	ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/?back="+id, http.Header{"X-Device": {device}})
	status := 0
	if resp != nil {
		status = resp.StatusCode
		resp.Body.Close()
	}
	return ws, status, err
}

// get asks the door's endpoint for path with the request changed by edit.
func get(t *testing.T, endpoint, path string, edit func(*http.Request)) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", endpoint+path, nil)
	if edit != nil {
		edit(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	b.Write(buf[:n])
	return resp.StatusCode, b.String()
}

// useOn has ann use tab on app, which serves it under a new token: the endpoint ann is given.
func (c *cluster) useOn(a, app *peer, tab string, port int) string {
	c.t.Helper()
	used := make(chan map[string]any, 1)
	go func() { used <- a.call("webtab.use", fmt.Sprintf(`"tab":%q,"request_id":"u-%s-%d"`, tab, tab, port)) }()
	app.notice("webtab_user")
	result(c.t, tell(c.t, app, tab, port, ""))
	return result(c.t, <-used)["endpoint"].(string)
}

// The page of a tab on another machine is served on this one with the app's refusals, and its one socket is joined to the app's back-dial.
func TestThePageOnAnotherMachineIsJoinedThroughTheDoor(t *testing.T) {
	c := newCluster(t)
	c.tabs.Grace = time.Minute
	air, a := c.device("air", "10.0.0.1"), c.agent()
	result(t, air.call("webtab.serve", `"request_id":"s1"`))
	result(t, tell(t, air, "t1", 4100, ""))
	endpoint := c.useOn(a, air, "t1", 4101)
	host := strings.TrimPrefix(endpoint, "http://")[:strings.Index(strings.TrimPrefix(endpoint, "http://"), "/")]
	if status, body := get(t, endpoint, "/json/version", nil); status != 200 || !strings.Contains(body, "Handline") {
		t.Fatalf("version: %d %s", status, body)
	}
	for name, edit := range map[string]func(*http.Request){
		"an Origin":      func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"a foreign Host": func(r *http.Request) { r.Host = "evil.example:" + strings.Split(host, ":")[1] },
	} {
		if status, _ := get(t, endpoint, "/json/list", edit); status != http.StatusForbidden {
			t.Errorf("%s: %d", name, status)
		}
	}
	if status, _ := get(t, strings.Replace(endpoint, endpoint[len(endpoint)-6:], "000000", 1), "/json/list", nil); status != http.StatusNotFound {
		t.Errorf("another token: %d", status)
	}
	status, body := get(t, endpoint, "/json/list", nil)
	wsURL := "ws://" + strings.TrimPrefix(endpoint, "http://") + "/devtools/page/page"
	if status != 200 || !strings.Contains(body, wsURL) || !strings.Contains(body, "https://example.com/") {
		t.Fatalf("list: %d %s", status, body)
	}
	door := backDoor(t, c.tabs)
	type dialed struct {
		ws  *websocket.Conn
		err error
	}
	agentSide := make(chan dialed, 1)
	go func() {
		ws, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if resp != nil {
			resp.Body.Close()
		}
		agentSide <- dialed{ws, err}
	}()
	ask := air.notice("webtab_dial")
	if ask["tab"] != "t1" {
		t.Fatalf("dial: %v", ask)
	}
	if _, status, _ := dialBack(door, ask["dial"].(string), "d3"); status != http.StatusForbidden {
		t.Fatalf("another device's back-dial: %d", status)
	}
	back, _, err := dialBack(door, ask["dial"].(string), "d1")
	if err != nil {
		t.Fatal(err)
	}
	got := <-agentSide
	if got.err != nil {
		t.Fatal(got.err)
	}
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil || resp == nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("a second socket: %v", err)
	}
	if err := got.ws.WriteMessage(websocket.TextMessage, []byte(`{"id":1,"method":"Page.navigate"}`)); err != nil {
		t.Fatal(err)
	}
	if _, m, err := back.ReadMessage(); err != nil || string(m) != `{"id":1,"method":"Page.navigate"}` {
		t.Fatalf("to the app: %s %v", m, err)
	}
	if err := back.WriteMessage(websocket.TextMessage, []byte(`{"id":1,"result":{}}`)); err != nil {
		t.Fatal(err)
	}
	if _, m, err := got.ws.ReadMessage(); err != nil || string(m) != `{"id":1,"result":{}}` {
		t.Fatalf("to the agent: %s %v", m, err)
	}
	air.cl.Close() // the Air drops off: the socket is cut, the page waits for it
	_ = got.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, _, err := got.ws.ReadMessage(); err == nil {
		t.Fatal("the socket outlived the Air's connection")
	}
	if status, body := get(t, endpoint, "/json/list", nil); status != http.StatusServiceUnavailable || !strings.Contains(body, "Air does not answer") {
		t.Fatalf("while the Air is away: %d %s", status, body)
	}
}

// The app gone, the agent's calls are refused naming its Mac; the same app back in time has its tabs again, under the same endpoint.
func TestATabWaitsForItsAppToComeBack(t *testing.T) {
	c := newCluster(t)
	c.tabs.Grace = 500 * time.Millisecond
	air, a := c.device("air", "10.0.0.1"), c.agent()
	result(t, air.call("webtab.serve", `"request_id":"s1"`))
	result(t, tell(t, air, "t1", 4100, ""))
	endpoint := c.useOn(a, air, "t1", 4101)
	air.cl.Close()
	deadline := time.Now().Add(5 * time.Second)
	var got map[string]any
	for got = a.call("webtab.mine", ``); gate(got) != ErrAwayGate && time.Now().Before(deadline); got = a.call("webtab.mine", ``) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(errText(got), "Air") || !strings.Contains(errText(got), "hl browser open") {
		t.Fatalf("while the Air is away: %v", got)
	}
	back := c.device("air", "10.0.0.1")
	result(t, back.call("webtab.serve", `"request_id":"s2"`))
	result(t, tell(t, back, "t1", 4101, ""))
	if n := back.notice("webtab_user"); n["tab"] != "t1" || n["agent"] != c.ann {
		t.Fatalf("the app back is not told its tab's user: %v", n)
	}
	if mine := result(t, a.call("webtab.mine", ``)); mine["endpoint"] != endpoint || mine["machine"] != "Air" {
		t.Fatalf("after the Air came back: %v", mine)
	}
	back.cl.Close() // back once more, without the tab: it goes with the grace all the same
	result(t, c.device("air", "10.0.0.1").call("webtab.serve", `"request_id":"s3"`))
	for got = a.call("webtab.mine", ``); gate(got) == ErrAwayGate || result(t, got)["tab"] != nil; got = a.call("webtab.mine", ``) {
		if time.Now().After(deadline) {
			t.Fatalf("the tab outlived its grace: %v", got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Open here gives the agent's page to the person's tab: the old one is let go of and closed, and the agent's next call says it moved.
func TestOpenHereMovesTheAgentsPage(t *testing.T) {
	c := newCluster(t)
	mini, air, a := c.local(), c.device("air", "10.0.0.1"), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	result(t, air.call("webtab.serve", `"request_id":"a1"`))
	c.open(a, mini, "t1", 4100)
	result(t, tell(t, air, "t2", 4200, ""))
	if got := air.call("webtab.here", `"agent":"`+c.ann+`","tab":"t9","request_id":"h0"`); !strings.Contains(errText(got), "no web tab t9") {
		t.Fatalf("a tab not told: %v", got)
	}
	if got := air.call("webtab.here", `"agent":"`+c.ann+`","tab":"t1","request_id":"h1"`); !strings.Contains(errText(got), "no web tab t1") {
		t.Fatalf("another app's tab: %v", got)
	}
	moved := make(chan map[string]any, 1)
	go func() { moved <- air.call("webtab.here", `"agent":"`+c.ann+`","tab":"t2","request_id":"h2"`) }()
	if n := air.notice("webtab_user"); n["tab"] != "t2" || n["agent"] != c.ann {
		t.Fatalf("the Air is not told: %v", n)
	}
	result(t, tell(t, air, "t2", 4201, ""))
	result(t, <-moved)
	if n := mini.notice("webtab_user"); n["tab"] != "t1" || n["agent"] != nil {
		t.Fatalf("the old tab is not let go of: %v", n)
	}
	if n := mini.notice("webtab_close"); n["tab"] != "t1" {
		t.Fatalf("the old tab opened for the agent is not closed: %v", n)
	}
	if got := result(t, a.call("webtab.mine", ``)); got["tab"] != "t2" || got["moved"] != "Air" || got["machine"] != "Air" {
		t.Fatalf("the agent's next call: %v", got)
	}
	if got := result(t, a.call("webtab.mine", ``)); got["moved"] != nil {
		t.Fatalf("the move is told twice: %v", got)
	}
}
