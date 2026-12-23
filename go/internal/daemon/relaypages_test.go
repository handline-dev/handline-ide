package daemon

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

func TestPaidRelayCarriesPagesUntilTheOwnerTokenExpires(t *testing.T) {
	t.Parallel()
	const paidPages, noRelayPages = true, false
	account := accounttest.Start()
	t.Cleanup(account.Close)
	daemon, tracker := startPort(t, func(cfg *Config) {
		cfg.AccountServer = account.URL
		cfg.Auth = fakeAuth{key: "k", agent: "alice"}
	})
	server := listen(t)
	mux := testServer().(*http.ServeMux)
	mux.HandleFunc("/asset", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "page asset") })
	go func() { _ = http.Serve(server, mux) }()
	port := tracker.serve(5252, procload.ProcEnv{Agent: "alice", Home: daemon.cfg.Home}, server)
	expires := time.Now().Add(8 * time.Second).Truncate(time.Second)
	account.OwnerPagesUntil.Store(expires.Unix())
	if _, err := daemon.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	home, master := joinPagesRelay(t, daemon)
	viewer := pageRelayRPC(t, home, master.Token)
	checkRelayPagesStatus(t, viewer, paidPages)
	if answer := askCall(t, viewer, "subscribe", map[string]any{"topics": []string{"status"}}); answer["result"] == nil {
		t.Fatalf("subscribe: %v", answer)
	}
	if answer := askCall(t, viewer, "screen.attach", map[string]any{"agent": "alice"}); !strings.Contains(fmt.Sprint(answer["error"]), rpc.SameNetworkOnly) {
		t.Fatalf("live screens over paid relay: %v", answer)
	}
	path := fmt.Sprintf("/port?node=%s&port=%d", url.QueryEscape(daemon.nodes.Self), port)
	auth := http.Header{"Authorization": {"Bearer " + master.Token}}
	checkRelayPageRefusal(t, home, path, nil, http.StatusUnauthorized, "no live paired device")
	checkRelayPageRefusal(t, home, "/webtab?back=missing", auth, http.StatusNotFound, "no page waits")
	webTab := openPaidWebTab(t, daemon, viewer, home, auth)
	if answer := askCall(t, viewer, "webtab.frame", map[string]any{"tab": "page"}); !strings.Contains(fmt.Sprint(answer["error"]), rpc.SameNetworkOnly) {
		t.Fatalf("live web tab frames over paid relay: %v", answer)
	}
	open := func() *websocket.Conn {
		ws, err := hlclient.DialRelayDoor(home, path, auth)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	carryRelayAsset(t, open())
	carried := &wsConn{Conn: open()}
	dialer := websocket.Dialer{NetDialContext: func(context.Context, string, string) (net.Conn, error) { return carried, nil }}
	hmr, resp, err := dialer.Dial("ws://localhost/echo", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	defer hmr.Close()
	if err := hmr.WriteMessage(websocket.TextMessage, []byte("hot reload")); err != nil {
		t.Fatal(err)
	}
	if _, payload, err := hmr.ReadMessage(); err != nil || string(payload) != "hot reload" {
		t.Fatalf("HMR: %q, %v", payload, err)
	}

	if err := carried.SetReadDeadline(expires.Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	var timeout net.Error
	if _, _, err := hmr.ReadMessage(); err == nil || time.Now().Before(expires) {
		t.Fatalf("HMR stream should close at expiry: %v", err)
	} else if errors.As(err, &timeout) && timeout.Timeout() {
		t.Fatalf("HMR stream stayed open: %v", err)
	}
	if err := webTab.SetReadDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := webTab.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		t.Fatalf("web tab stream did not close normally at expiry: %v", err)
	}
	for _, route := range []string{path, "/webtab?back=missing"} {
		checkRelayPageRefusal(t, home, route, auth, http.StatusForbidden, rpc.SameNetworkOnly)
	}
	waitRelayPagesChanged(t, viewer, noRelayPages)
	checkRelayPagesStatus(t, viewer, noRelayPages)
	carryRelayAsset(t, mustOpen(t, daemon, master.Token, port))

	// The relay reconnects with a fresh token with no claim. The same refusal and ordinary RPC work on the new link.
	account.OwnerPagesUntil.Store(0)
	owner, _ := accountsrv.Load(daemon.cfg.Home)
	account.Relay.Kick(owner.Device)
	if err := viewer.ws.SetReadDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	for {
		if _, _, err := viewer.ws.ReadMessage(); err != nil {
			if errors.As(err, &timeout) && timeout.Timeout() {
				t.Fatalf("the old RPC link stayed open: %v", err)
			}
			break
		}
	}
	fresh := pageRelayRPC(t, home, master.Token)
	checkRelayPagesStatus(t, fresh, noRelayPages)
	checkRelayPageRefusal(t, home, path, auth, http.StatusForbidden, rpc.SameNetworkOnly)
}

// A direct subscriber can see an available grant in a read before the health watcher
// has sampled it. The grant's end still has to update that subscriber over the feed.
func TestRelayPageGrantStopPublishesWithoutAHealthTick(t *testing.T) {
	t.Parallel()
	const available, unavailable = true, false
	daemon, account := startSignedIn(t, func(cfg *Config) {
		cfg.HealthEvery = time.Hour // leave the periodic watcher out of the test
	})
	token, _ := pair(t, daemon, "direct viewer")
	viewer := helloAs(t, daemon, token)
	checkRelayPagesStatus(t, viewer, unavailable)
	if answer := askCall(t, viewer, "subscribe", map[string]any{"topics": []string{"status"}}); answer["result"] == nil {
		t.Fatalf("subscribe: %v", answer)
	}
	account.OwnerPagesUntil.Store(time.Now().Add(time.Hour).Unix())
	if _, err := daemon.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	waitRelayPagesChanged(t, viewer, available)
	checkRelayPagesStatus(t, viewer, available)
	daemon.net.stopRelay()
	waitRelayPagesChanged(t, viewer, unavailable)
	checkRelayPagesStatus(t, viewer, unavailable)
}

func joinPagesRelay(t *testing.T, daemon *Daemon) (string, joined.Master) {
	t.Helper()
	query, ok := daemon.relayLink()
	if !ok {
		t.Fatal("no relay pairing ticket")
	}
	code, _, _ := daemon.dev.PairAt(time.Minute, devices.Door{}, "")
	link := "https://127.0.0.1:1/#pair=" + url.QueryEscape(code) + "&" + query.Encode()
	home := t.TempDir()
	t.Cleanup(func() {
		hlclient.LetRelayGo(home)
		_ = joined.Forget(home)
		_ = accountsrv.Forget(home)
	})
	master, err := hlclient.Join(home, link, "viewer", "ios", "", "viewer-hardware")
	if err != nil {
		t.Fatal(err)
	}
	return home, master
}

func pageRelayRPC(t *testing.T, home, token string) *wsClient {
	t.Helper()
	ws, err := hlclient.DialRelayDoor(home, "/rpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	client := &wsClient{t: t, ws: ws}
	answer := askCall(t, client, "hello", map[string]any{"client": "test/1", "protocol": rpc.Protocol, "token": token})
	if answer["result"] == nil {
		t.Fatalf("relay hello: %v", answer)
	}
	return client
}

func checkRelayPageRefusal(t *testing.T, home, path string, headers http.Header, status int, reason string) {
	t.Helper()
	ws, err := hlclient.DialRelayDoor(home, path, headers)
	if ws != nil {
		ws.Close()
	}
	var refused *hlclient.DoorRefused
	if !errors.As(err, &refused) || refused.Status != status || !strings.Contains(refused.Said, reason) {
		t.Fatalf("%s: expected %d %q, got %v", path, status, reason, err)
	}
}

func carryRelayAsset(t *testing.T, socket *websocket.Conn) {
	t.Helper()
	conn := &wsConn{Conn: socket}
	defer conn.Close()
	if _, err := fmt.Fprint(conn, "GET /asset HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	reply, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reply.Body.Close()
	body, err := io.ReadAll(reply.Body)
	if err != nil || reply.StatusCode != http.StatusOK || string(body) != "page asset" {
		t.Fatalf("asset: %d %q %v", reply.StatusCode, body, err)
	}
}

func waitRelayPagesChanged(t *testing.T, viewer *wsClient, available bool) {
	t.Helper()
	for end := time.Now().Add(hangWait); time.Now().Before(end); {
		event, ok := viewer.next(time.Until(end))
		if !ok {
			break
		}
		if params, ok := event["params"].(map[string]any); ok && params["type"] == "status.changed" {
			if data, ok := params["data"].(map[string]any); ok && data["relay_pages"] == available {
				return
			}
		}
	}
	t.Fatalf("no status.changed with relay_pages: %t", available)
}

func checkRelayPagesStatus(t *testing.T, viewer *wsClient, available bool) {
	t.Helper()
	answer := askCall(t, viewer, "daemon.status", map[string]any{})
	if status, ok := answer["result"].(map[string]any); !ok || status["relay_pages"] != available {
		t.Fatalf("expected relay_pages: %t, got %v", available, answer)
	}
}

// openPaidWebTab connects a local agent to the owner app's page and returns the app's back-dial.
func openPaidWebTab(t *testing.T, daemon *Daemon, app *wsClient, home string, auth http.Header) *websocket.Conn {
	t.Helper()
	if answer := askCall(t, app, "webtab.serve", map[string]any{"request_id": "serve"}); answer["result"] == nil {
		t.Fatalf("serve web tabs: %v", answer)
	}
	agent := pipeTo(t, daemon, "")
	agent.say(`{"jsonrpc":"2.0","id":21,"method":"webtab.open","params":{"request_id":"open","url":"https://example.com"}}`)
	opened := nextPageNotice(t, app, "webtab_open")
	params := map[string]any{
		"tab": "demo", "open": opened["open"], "request_id": "set",
		"url": "https://example.com", "title": "Demo",
		"endpoint": "http://127.0.0.1:4100/" + strings.Repeat("a", 64),
	}
	if answer := askCall(t, app, "webtab.set", params); answer["result"] == nil {
		t.Fatalf("set web tab: %v", answer)
	}
	nextPageNotice(t, app, "webtab_user")
	delete(params, "open")
	params["endpoint"], params["request_id"] = "http://127.0.0.1:4100/"+strings.Repeat("b", 64), "set-fresh"
	if answer := askCall(t, app, "webtab.set", params); answer["result"] == nil {
		t.Fatalf("set assigned web tab: %v", answer)
	}
	answer := agent.next()
	page, ok := answer["result"].(map[string]any)
	if !ok {
		t.Fatalf("open web tab: %v", answer)
	}
	address := "ws://" + strings.TrimPrefix(page["endpoint"].(string), "http://") + "/devtools/page/page"
	type dialResult struct {
		ws  *websocket.Conn
		err error
	}
	dialed := make(chan dialResult, 1)
	go func() {
		ws, resp, err := websocket.DefaultDialer.Dial(address, nil)
		if resp != nil {
			resp.Body.Close()
		}
		dialed <- dialResult{ws, err}
	}()
	notice := nextPageNotice(t, app, "webtab_dial")
	back, err := hlclient.DialRelayDoor(home, "/webtab?back="+url.QueryEscape(notice["dial"].(string)), auth)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { back.Close() })
	side := <-dialed
	if side.err != nil {
		t.Fatal(side.err)
	}
	t.Cleanup(func() { side.ws.Close() })
	message := `{"id":1,"method":"Page.enable"}`
	if err := side.ws.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
		t.Fatal(err)
	}
	if err := back.SetReadDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	if _, seen, err := back.ReadMessage(); err != nil || string(seen) != message {
		t.Fatalf("DevTools message: %s %v", seen, err)
	}
	return back
}

func nextPageNotice(t *testing.T, client *wsClient, method string) map[string]any {
	t.Helper()
	for end := time.Now().Add(hangWait); time.Now().Before(end); {
		notice, ok := client.next(time.Until(end))
		if !ok {
			break
		}
		if notice["method"] == method {
			return notice["params"].(map[string]any)
		}
	}
	t.Fatalf("no %s notice", method)
	return nil
}
