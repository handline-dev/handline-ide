package daemon

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

func dialRunning(d *Daemon, token, thing string, port int) (*websocket.Conn, int) {
	return dialRunningNode(d, token, d.nodes.Self, thing, "127.0.0.1", port)
}

func dialRunningNode(d *Daemon, token, node, thing, address string, port int) (*websocket.Conn, int) {
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	query := url.Values{"id": {node + "/" + thing}, "address": {address}, "port": {fmt.Sprint(port)}}
	ws, response, err := dialer.Dial("wss://"+networkAddr(d)+"/running?"+query.Encode(), http.Header{"Authorization": {"Bearer " + token}})
	if response != nil {
		defer response.Body.Close()
	}
	if err != nil {
		if response == nil {
			return nil, 0
		}
		return nil, response.StatusCode
	}
	return ws, response.StatusCode
}

func linkRunningRunner(t *testing.T, d *Daemon, node string, old bool) (string, <-chan map[string]any, <-chan string) {
	t.Helper()
	code, _ := pairCode(d.dev)
	joined := joinAs(t, d, code, "box", "server", node)["result"].(map[string]any)
	token := joined["token"].(string)
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	ws, response, err := dialer.Dial("wss://"+networkAddr(d)+"/rpc", nil)
	if response != nil {
		response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	asks := make(chan map[string]any, 1)
	methods := make(chan string, 8)
	link := rpc.NewLink(rpc.NewWSTransport(ws), func(method string, params map[string]any) (any, error) {
		if method == "runner.running.open" {
			methods <- method
			if old {
				return nil, rpc.BadRequestError("no such method", "method", rpc.NoSuchMethod)
			}
			asks <- params
			return map[string]any{"accepted": true}, nil
		}
		if method == "runner.port.open" {
			methods <- method
		}
		if method == "runner.home" {
			return map[string]any{"home": t.TempDir()}, nil
		}
		return map[string]any{}, nil
	})
	go func() { _ = link.Run(time.Minute) }()
	t.Cleanup(link.Close)
	if _, err := link.Call("hello", map[string]any{"client": runner.Client, "protocol": rpc.Protocol, "token": token}, hangWait); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(hangWait); !d.nodes.IsLinked(node); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("runner did not link")
		}
	}
	return token, asks, methods
}

func TestRunningDoorRelaysOnlyTheNamedRunner(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	d := startNet(t)
	owner, _ := pair(t, d, "owner-device")
	const currentRunner = false
	runnerToken, asks, _ := linkRunningRunner(t, d, "node-box", currentRunner)
	other, _, _ := linkRunningRunner(t, d, "node-other", currentRunner)
	result := make(chan *websocket.Conn, 1)
	go func() { ws, _ := dialRunningNode(d, owner, "node-box", "111.42", "0.0.0.0", 5173); result <- ws }()
	ask := <-asks
	id, _ := ask["id"].(string)
	if ask["thing"] != "111.42" || ask["address"] != "0.0.0.0" || id == "" {
		t.Fatalf("ask: %v", ask)
	}
	if back, status, _ := dialBack(d, other, id); back != nil || status != 403 {
		t.Fatalf("foreign back: %v %d", back, status)
	}
	back, status, why := dialBack(d, runnerToken, id)
	if back == nil {
		t.Fatalf("back: %d %s", status, why)
	}
	defer back.Close()
	ws := <-result
	if ws == nil {
		t.Fatal("viewer was refused")
	}
	defer ws.Close()
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	_, message, err := back.ReadMessage()
	if err != nil || string(message) != "hello" {
		t.Fatalf("message=%q error=%v", message, err)
	}
}

func TestRunningDoorNeverFallsBackForAnOldRunner(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	d := startNet(t)
	owner, _ := pair(t, d, "owner-device")
	const oldRunner = true
	_, _, methods := linkRunningRunner(t, d, "node-box", oldRunner)
	if ws, status := dialRunningNode(d, owner, "node-box", "111.42", "127.0.0.1", 5173); ws != nil || status != 501 {
		t.Fatalf("old runner: %v %d", ws, status)
	}
	if method := <-methods; method != "runner.running.open" {
		t.Fatalf("method %q", method)
	}
	select {
	case method := <-methods:
		t.Fatalf("unexpected fallback %q", method)
	default:
	}
}

func TestRunningDoorClosesWhenOwnerIsDemotedDuringCheck(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	d, _ := startPort(t)
	person, code := member(t, d, "member")
	token := joinAs(t, d, code, "device", "ios", "")["result"].(map[string]any)["token"].(string)
	kept := protected.New(d.cfg.Home)
	if err := owners.Keep(kept, person, "owner"); err != nil {
		t.Fatal(err)
	}
	server := listen(t)
	go func() {
		conn, err := server.Accept()
		if err == nil {
			defer conn.Close()
			_, _ = io.Copy(io.Discard, conn)
		}
	}()
	port := server.Addr().(*net.TCPAddr).Port
	second := make(chan struct{})
	release := make(chan struct{})
	var reads atomic.Int32
	d.cleaner = &housekeeping.Orphans{Processes: func() ([]procload.Proc, bool) {
		return []procload.Proc{{PID: 111, PPID: 1, Start: 42, Agent: "a1", Mine: true}}, true
	},
		ReadNetwork: func(context.Context) ([]procload.Listener, []procload.Raw, error) {
			if reads.Add(1) == 2 {
				close(second)
				<-release
			}
			return []procload.Listener{{PID: 111, Addr: "127.0.0.1", Port: port}}, []procload.Raw{{PID: 111, PPID: 1, Start: 42}}, nil
		}}
	type answer struct {
		ws     *websocket.Conn
		status int
	}
	result := make(chan answer, 1)
	go func() { ws, status := dialRunning(d, token, "111.42", port); result <- answer{ws, status} }()
	select {
	case <-second:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("post-connect check did not begin")
	}
	if err := owners.Keep(kept, person, "member"); err != nil {
		close(release)
		t.Fatal(err)
	}
	close(release)
	got := <-result
	if got.ws == nil || got.status != 101 {
		t.Fatalf("expected upgrade then close, got %v %d", got.ws, got.status)
	}
	defer got.ws.Close()
	if err := got.ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := got.ws.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		t.Fatalf("demoted stream stayed open: %v", err)
	}
}

func TestRunningDoorOpensOnlyTheRecordedOwnerServer(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	d, _ := startPort(t)
	owner, ownerID := pair(t, d, "owner-device")
	_, code := member(t, d, "member")
	memberToken := joinAs(t, d, code, "member-device", "ios", "")["result"].(map[string]any)["token"].(string)
	server := listen(t)
	go func() {
		for {
			conn, err := server.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); _, _ = io.Copy(conn, conn) }()
		}
	}()
	port := server.Addr().(*net.TCPAddr).Port
	var reads atomic.Int32
	var changed atomic.Bool
	d.cleaner = &housekeeping.Orphans{Processes: func() ([]procload.Proc, bool) {
		return []procload.Proc{{PID: 111, PPID: 1, Start: 42, Agent: "a1", Mine: true}}, true
	},
		ReadNetwork: func(context.Context) ([]procload.Listener, []procload.Raw, error) {
			count := reads.Add(1)
			pid := 111
			if changed.Load() && count%2 == 0 {
				pid = 222
			}
			return []procload.Listener{{PID: pid, Addr: "127.0.0.1", Port: port}}, []procload.Raw{{PID: 111, PPID: 1, Start: 42}, {PID: 222, PPID: 1, Start: 43}}, nil
		}}
	if ws, status := dialRunning(d, memberToken, "111.42", port); ws != nil || status != 403 {
		t.Fatalf("member: %v %d", ws, status)
	}
	if ws, status := dialRunning(d, owner, "111.41", port); ws != nil || status != 410 {
		t.Fatalf("old tree: %v %d", ws, status)
	}
	ws, status := dialRunning(d, owner, "111.42", port)
	if ws == nil || status != 101 {
		t.Fatalf("owner: %v %d", ws, status)
	}
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	_, echoed, err := ws.ReadMessage()
	if err != nil || string(echoed) != "hello" {
		t.Fatalf("echo=%q error=%v", echoed, err)
	}
	changed.Store(true)
	reads.Store(0)
	if ws, status := dialRunning(d, owner, "111.42", port); ws != nil || status != 409 {
		t.Fatalf("changed: %v %d", ws, status)
	}
	if _, err := d.dev.Revoke(ownerID); err != nil {
		t.Fatal(err)
	}
	if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		t.Fatalf("revoked stream stayed open: %v", err)
	}
}
