package daemon

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

// fakeRunner is a runner's link to d as node, whose runner.port.open is open; every other call of the master's is answered empty.
type fakeRunner struct {
	token string
	asks  chan map[string]any
}

func linkFakeRunner(t *testing.T, d *Daemon, node string, open func(p map[string]any) (any, error)) *fakeRunner {
	t.Helper()
	code, _ := pairCode(d.dev)
	got := joinAs(t, d, code, "box", "server", node)["result"].(map[string]any)
	f := &fakeRunner{token: got["token"].(string), asks: make(chan map[string]any, 8)}
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	ws, resp, err := dialer.Dial("wss://"+networkAddr(d)+"/rpc", nil)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	l := rpc.NewLink(rpc.NewWSTransport(ws), func(method string, p map[string]any) (any, error) {
		switch method {
		case "runner.port.open":
			f.asks <- p
			return open(p)
		case "runner.home":
			return map[string]any{"home": t.TempDir()}, nil
		}
		return map[string]any{}, nil
	})
	go func() { _ = l.Run(time.Minute) }()
	t.Cleanup(l.Close)
	if _, err := l.Call("hello", map[string]any{"client": runner.Client, "protocol": rpc.Protocol, "token": f.token}, hangWait); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(hangWait); !d.nodes.IsLinked(node); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the fake runner never linked")
		}
	}
	return f
}

// dialBack is a back-dial to d's /port for id with token: the WebSocket, or nil with the refusal's status and line.
func dialBack(d *Daemon, token, id string) (*websocket.Conn, int, string) {
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	ws, resp, err := dialer.Dial("wss://"+networkAddr(d)+"/port?back="+id, http.Header{"Authorization": {"Bearer " + token}})
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp == nil {
			return nil, 0, err.Error()
		}
		var b strings.Builder
		buf := make([]byte, 512)
		n, _ := resp.Body.Read(buf)
		b.Write(buf[:n])
		return nil, resp.StatusCode, strings.TrimSpace(b.String())
	}
	return ws, resp.StatusCode, ""
}

// A viewer's /port for a runner's machine is joined to the back-dial that names the id the runner was asked with: only that runner's
// token takes it, and bytes pass both ways.
func TestPortRelaysARunnersServerByTheBackDialsID(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	viewer, _ := pair(t, d, "air")
	other, _ := pair(t, d, "phone")
	accept := func(map[string]any) (any, error) { return map[string]any{"accepted": true}, nil }
	box := linkFakeRunner(t, d, "n-box", accept)

	opened := make(chan *websocket.Conn, 1)
	go func() {
		ws, status, says := openPort(d, viewer, "n-box", 5173, "")
		if ws == nil {
			t.Errorf("the viewer was refused: %d %s", status, says)
		}
		opened <- ws
	}()
	ask := <-box.asks
	id, _ := ask["id"].(string)
	if port, _ := rpc.AsInt(ask["port"]); id == "" || port != 5173 {
		t.Fatalf("runner.port.open %v", ask)
	}
	if ws, status, says := dialBack(d, box.token, "not-"+id); ws != nil || status != 404 || !strings.Contains(says, "no relay waits") {
		t.Fatalf("an id nobody waits for: %d %q", status, says)
	}
	if ws, status, says := dialBack(d, other, id); ws != nil || status != 403 || !strings.Contains(says, "not the runner's") {
		t.Fatalf("another device's token: %d %q", status, says)
	}
	back, status, says := dialBack(d, box.token, id)
	if back == nil {
		t.Fatalf("the runner's back-dial: %d %q", status, says)
	}
	defer back.Close()
	ws := <-opened
	if ws == nil {
		return
	}
	defer ws.Close()
	if err := ws.WriteMessage(websocket.BinaryMessage, []byte("GET / HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	if _, b, err := back.ReadMessage(); err != nil || string(b) != "GET / HTTP/1.1\r\n\r\n" {
		t.Fatalf("the runner read %q %v", b, err)
	}
	if err := back.WriteMessage(websocket.BinaryMessage, []byte("HTTP/1.1 200 OK\r\n")); err != nil {
		t.Fatal(err)
	}
	if _, b, err := ws.ReadMessage(); err != nil || string(b) != "HTTP/1.1 200 OK\r\n" {
		t.Fatalf("the viewer read %q %v", b, err)
	}
	if again, status, _ := dialBack(d, box.token, id); again != nil || status != 404 {
		t.Fatalf("a second back-dial with a used id: %d", status)
	}
	// The page's bytes count as screen traffic for the viewer (a device of no kind) and the runner each; the runner's link as the rest.
	waitTraffic(t, d, traffic.Other, traffic.Screen, [4]int64{1, 1, 18, 17})
	waitTraffic(t, d, traffic.Computer, traffic.Screen, [4]int64{1, 1, 17, 18})
	if got := countedTraffic(t, d, traffic.Computer, traffic.Rest); got[0] == 0 || got[1] == 0 {
		t.Errorf("the runner's link counted %v", got)
	}
	back.Close()
	if err := ws.SetReadDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.ReadMessage(); err == nil {
		t.Fatal("the runner's end closed and the viewer's stayed open")
	}
}

// A relay is refused before the viewer's upgrade: a machine not in the cluster, a runner that is offline, a runner's own refusal, and
// no back-dial in time, after which a late back-dial finds nobody waiting.
func TestPortRelayRefusesWithAStatusAndAReason(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	d.backs.wait = 200 * time.Millisecond
	viewer, _ := pair(t, d, "air")
	box := linkFakeRunner(t, d, "n-box", func(p map[string]any) (any, error) {
		if port, _ := rpc.AsInt(p["port"]); port == 1 {
			machine, _ := p["machine"].(string)
			return nil, rpc.NotFoundError("no agent's server listens on port 1 on " + machine)
		}
		return map[string]any{"accepted": true}, nil
	})
	code, _ := pairCode(d.dev)
	joinAs(t, d, code, "mini", "mac", "n-mini")
	for _, c := range []struct {
		node   string
		port   int
		status int
		says   string
	}{
		{"n-nowhere", 2, 404, `machine "n-nowhere" is not in this cluster`},
		{"n-mini", 2, 503, "mini is offline"},
		{"n-box", 1, 404, "no agent's server listens on port 1 on box"},
		{"n-box", 2, 504, "box did not dial back within 200ms"},
	} {
		ws, status, says := openPort(d, viewer, c.node, c.port, "")
		if ws != nil {
			ws.Close()
		}
		if status != c.status || !strings.Contains(says, c.says) {
			t.Errorf("%+v: %d %q", c, status, says)
		}
	}
	var late string
	for len(box.asks) > 0 {
		p := <-box.asks
		late, _ = p["id"].(string)
	}
	if ws, status, _ := dialBack(d, box.token, late); ws != nil || status != 404 {
		t.Fatalf("a back-dial after the wait: %d", status)
	}
	d.backs.mu.Lock()
	defer d.backs.mu.Unlock()
	if got := fmt.Sprint(len(d.backs.by)); got != "0" {
		t.Fatalf("%s relays still wait", got)
	}
}

// A member's device opens through a runner only a server its heartbeat lists for an agent whose session is theirs: one of the owner's
// agent, one the runner lists for both, and one it lists for nobody are refused before the runner is asked. The owner's device asks
// for any.
func TestPortRelayAsksTheRunnerOnlyForAServerOfTheViewersOwnAgent(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	d.backs.wait = 200 * time.Millisecond
	owner, _ := pair(t, d, "air")
	kimKey, code := member(t, d, "Kim")
	kim := joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string)
	boardAgents(t, d, kimKey)
	box := linkFakeRunner(t, d, "n-box", func(map[string]any) (any, error) { return map[string]any{"accepted": true}, nil })
	d.nodes.Hear("n-box", runner.Beat{Sessions: []runner.BeatSession{
		{Agent: "a91", Handle: "%1", Servers: []procload.Server{{PID: 30, Port: 5001}, {PID: 31, Port: 5003}}},
		{Agent: "a92", Handle: "%2", Servers: []procload.Server{{PID: 40, Port: 5002}, {PID: 41, Port: 5003, Addr: "127.0.0.1"}}},
	}}, time.Now())
	for _, c := range []struct {
		who, token string
		port       int
		status     int
		says       string
	}{
		{"Kim", kim, 5001, 403, "refused: the server on port 5001 is an agent's whose session is another person's"},
		{"Kim", kim, 5003, 403, "refused: the server on port 5003 is an agent's whose session is another person's"},
		{"Kim", kim, 5004, 404, "refused: no agent's server listens on port 5004 on box"},
		{"Kim", kim, 5002, 504, "box did not dial back"},
		{"the owner", owner, 5001, 504, "box did not dial back"},
		{"the owner", owner, 5004, 504, "box did not dial back"},
	} {
		ws, status, says := openPort(d, c.token, "n-box", c.port, "")
		if ws != nil {
			ws.Close()
		}
		if status != c.status || !strings.Contains(says, c.says) {
			t.Errorf("%s, port %d: %d %q", c.who, c.port, status, says)
		}
		asked := len(box.asks)
		for len(box.asks) > 0 {
			<-box.asks
		}
		if want := c.status == 504; (asked == 1) != want {
			t.Errorf("%s, port %d: the runner was asked %d times", c.who, c.port, asked)
		}
	}
}

// A runner that dialled back but whose answer failed leaves nothing open: its back-dial is closed and the viewer refused.
func TestPortRelayClosesABackDialWhoseAskFailed(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	viewer, _ := pair(t, d, "air")
	backs := make(chan *websocket.Conn, 1)
	var box *fakeRunner
	box = linkFakeRunner(t, d, "n-box", func(p map[string]any) (any, error) {
		id, _ := p["id"].(string)
		ws, status, says := dialBack(d, box.token, id)
		if ws == nil {
			t.Errorf("the back-dial: %d %s", status, says)
		}
		backs <- ws
		return nil, errors.New("the link broke")
	})
	if ws, status, says := openPort(d, viewer, "n-box", 2, ""); ws != nil || status != 502 || !strings.Contains(says, "the link broke") {
		t.Fatalf("%d %q", status, says)
	}
	back := <-backs
	if back == nil {
		return
	}
	defer back.Close()
	if err := back.SetReadDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := back.ReadMessage(); err == nil {
		t.Fatal("the back-dial stayed open")
	}
}

// countedTraffic is what d counted for one kind of device and traffic, written first: messages in and out, bytes in and out.
func countedTraffic(t *testing.T, d *Daemon, device, kind string) (got [4]int64) {
	t.Helper()
	if err := d.traffic.Flush(d.db); err != nil {
		t.Fatal(err)
	}
	if err := d.db.QueryRow(`SELECT COALESCE(SUM(msgs_in), 0), COALESCE(SUM(msgs_out), 0), COALESCE(SUM(bytes_in), 0),
		COALESCE(SUM(bytes_out), 0) FROM traffic_hours WHERE device = ? AND traffic = ?`, device, kind).Scan(&got[0], &got[1], &got[2], &got[3]); err != nil {
		t.Fatal(err)
	}
	return got
}

// waitTraffic waits for d to have counted want, as countedTraffic says it: a pipe counts a message once it has passed it on.
func waitTraffic(t *testing.T, d *Daemon, device, kind string, want [4]int64) {
	t.Helper()
	var got [4]int64
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if got = countedTraffic(t, d, device, kind); got == want {
			return
		}
	}
	t.Errorf("%s %s traffic: %v, want %v", device, kind, got, want)
}
