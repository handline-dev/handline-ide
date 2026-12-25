package daemon

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
)

// machine is the process table and sockets a test daemon's tracker reads.
type machine struct {
	mu     sync.Mutex
	rows   []procload.Raw
	listen []procload.Listener
	env    map[int]procload.ProcEnv
}

// serve has pid, of env, listen on ln's port at 0.0.0.0 with its shell gone (reparented to init).
func (m *machine) serve(pid int, env procload.ProcEnv, ln net.Listener) int {
	return m.serveAt(pid, env, "0.0.0.0", ln.Addr().(*net.TCPAddr).Port)
}

// serveAt has pid, of env, listed as listening on port at addr.
func (m *machine) serveAt(pid int, env procload.ProcEnv, addr string, port int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, procload.Raw{PID: pid, PPID: 1, Start: 1, Cmd: "node dev-server.js"})
	m.listen = append(m.listen, procload.Listener{PID: pid, Addr: addr, Port: port})
	m.env[pid] = env
	return port
}

// startPort is a network daemon, set as set says, whose tracker reads m, sampled every few milliseconds.
func startPort(t *testing.T, set ...func(*Config)) (*Daemon, *machine) {
	t.Helper()
	cfg := tlsConfig(t, t.TempDir())
	for _, f := range set {
		f(&cfg)
	}
	m := &machine{env: map[int]procload.ProcEnv{}}
	cfg.Load = &procload.Tracker{
		Interval:  20 * time.Millisecond, // sampled by the daemon's own loop, which one sample at a time keeps in order
		PageProbe: func(procload.Server) bool { return false },
		Table: func() ([]procload.Raw, error) {
			m.mu.Lock()
			defer m.mu.Unlock()
			return append([]procload.Raw(nil), m.rows...), nil
		},
		Listen: func() ([]procload.Listener, error) {
			m.mu.Lock()
			defer m.mu.Unlock()
			return append([]procload.Listener(nil), m.listen...), nil
		},
		EnvOf: func(pid int) (procload.ProcEnv, bool) {
			m.mu.Lock()
			defer m.mu.Unlock()
			e, ok := m.env[pid]
			return e, ok
		},
		Machine: func() (sysres.Machine, error) { return sysres.Machine{}, nil },
		Disk:    func(string) (int64, int64, error) { return 0, 0, nil },
		Home:    cfg.Home,
	}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d, m
}

// openPort dials /port: the WebSocket, or nil with the refusal's status and line.
func openPort(d *Daemon, token, node string, port int, origin string) (ws *websocket.Conn, status int, says string) {
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	h := http.Header{}
	if token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		h.Set("Origin", origin)
	}
	ws, resp, err := dialer.Dial(fmt.Sprintf("wss://%s/port?node=%s&port=%d", networkAddr(d), node, port), h)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp == nil {
			return nil, 0, err.Error()
		}
		b, _ := io.ReadAll(resp.Body)
		return nil, resp.StatusCode, strings.TrimSpace(string(b))
	}
	return ws, resp.StatusCode, ""
}

// mustOpen is openPort that opened.
func mustOpen(t *testing.T, d *Daemon, token string, port int) *websocket.Conn {
	t.Helper()
	ws, status, says := openPort(d, token, d.nodes.Self, port, "")
	if ws == nil {
		t.Fatalf("refused: %d %s", status, says)
	}
	t.Cleanup(func() { ws.Close() })
	return ws
}

// wsConn is a net.Conn over the binary frames of ws, as the app's forwarder carries one.
type wsConn struct {
	*websocket.Conn
	r io.Reader
}

func (c *wsConn) Read(p []byte) (int, error) {
	for {
		if c.r != nil {
			n, err := c.r.Read(p)
			if !errors.Is(err, io.EOF) {
				return n, err
			}
			c.r = nil
			if n > 0 {
				return n, nil
			}
		}
		_, r, err := c.NextReader()
		if err != nil {
			return 0, err
		}
		c.r = r
	}
}

func (c *wsConn) Write(p []byte) (int, error) {
	if err := c.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *wsConn) SetDeadline(t time.Time) error {
	if err := c.SetReadDeadline(t); err != nil {
		return err
	}
	return c.SetWriteDeadline(t)
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// bigBody is the size of the body testServer's /big sends.
const bigBody = 30 << 20

// testServer is an agent's dev server: /big sends bigBody zero bytes, and /echo is a WebSocket that sends back each message.
func testServer() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(bigBody))
		_, _ = io.CopyN(w, zeros{}, bigBody)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			k, b, err := ws.ReadMessage()
			if err != nil || ws.WriteMessage(k, b) != nil {
				return
			}
		}
	})
	return mux
}

// carriesBigBodyAndWebSocket fetches testServer's /big through one connection open gives and talks to its /echo through another.
func carriesBigBodyAndWebSocket(t *testing.T, open func() *websocket.Conn) {
	t.Helper()
	c := &wsConn{Conn: open()}
	if _, err := fmt.Fprintf(c, "GET /big HTTP/1.1\r\nHost: localhost\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if n, err := io.Copy(io.Discard, res.Body); n != bigBody || err != nil {
		t.Fatalf("%d bytes, %v", n, err)
	}

	carried := &wsConn{Conn: open()}
	dialer := websocket.Dialer{NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return carried, nil }}
	inner, resp, err := dialer.Dial("ws://localhost/echo", nil)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer inner.Close()
	if err := inner.WriteMessage(websocket.TextMessage, []byte("hot reload")); err != nil {
		t.Fatal(err)
	}
	if _, b, err := inner.ReadMessage(); err != nil || string(b) != "hot reload" {
		t.Fatalf("%q %v", b, err)
	}
}

// A paired device opens an agent's server through /port: a 30 MB body and a WebSocket echo pass, from a server whose shell has exited.
func TestPortCarriesABigBodyAndAWebSocket(t *testing.T) {
	d, m := startPort(t)
	token, _ := pair(t, d, "air")
	ln := listen(t)
	go func() { _ = http.Serve(ln, testServer()) }()
	port := m.serve(4242, procload.ProcEnv{Agent: "alice", Home: d.cfg.Home}, ln)
	carriesBigBodyAndWebSocket(t, func() *websocket.Conn { return mustOpen(t, d, token, port) })
	got := countedTraffic(t, d, traffic.Other, traffic.Screen)
	for end := time.Now().Add(hangWait); got[3] < bigBody && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		got = countedTraffic(t, d, traffic.Other, traffic.Screen) // a pipe counts a message once it has passed it on
	}
	if got[3] < bigBody || got[2] == 0 {
		t.Errorf("the page's traffic counted %v", got)
	}
}

// Each refusal is a status and its reason before the upgrade: no proof, a page of another origin, another machine, a port no agent of
// this home serves (none at all, or another home's agent of the same name), nothing answering, and a revoked device.
func TestPortRefusesWithAStatusAndAReason(t *testing.T) {
	d, m := startPort(t)
	token, id := pair(t, d, "air")
	stranger := m.serve(5000, procload.ProcEnv{Agent: "alice", Home: t.TempDir()}, listen(t))
	mine := m.serve(5001, procload.ProcEnv{Agent: "alice", Home: d.cfg.Home}, listen(t))
	free := listen(t).Addr().(*net.TCPAddr).Port
	gone := listen(t)
	dead := m.serve(5002, procload.ProcEnv{Agent: "alice", Home: d.cfg.Home}, gone)
	gone.Close()
	self := d.nodes.Self
	for _, c := range []struct {
		token, node, origin string
		port, status        int
		says                string
	}{
		{"", self, "", mine, 401, "no live paired device's token"},
		{"nope", self, "", mine, 401, "no live paired device's token"},
		{token, self, "https://evil.example", mine, 403, "another origin"},
		{token, "elsewhere", "", mine, 404, `machine "elsewhere" is not in this cluster`},
		{token, self, "", 0, 400, "port must be"},
		{token, self, "", free, 404, fmt.Sprintf("no agent's server listens on port %d", free)},
		{token, self, "", stranger, 404, fmt.Sprintf("no agent's server listens on port %d", stranger)},
		{token, self, "", dead, 502, fmt.Sprintf("nothing answers at port %d", dead)},
	} {
		ws, status, says := openPort(d, c.token, c.node, c.port, c.origin)
		if ws != nil {
			ws.Close()
		}
		if status != c.status || !strings.Contains(says, c.says) {
			t.Errorf("%+v: %d %q", c, status, says)
		}
	}
	ws := mustOpen(t, d, token, mine)
	if _, err := d.dev.Revoke(id); err != nil {
		t.Fatal(err)
	}
	if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		t.Fatalf("a revoked device's splice stayed open: %v", err)
	}
	if _, status, _ := openPort(d, token, self, mine, ""); status != 401 {
		t.Fatalf("a revoked device: %d", status)
	}
}

// boardAgents puts on d's board the owner's agent a91 and one of person's, a92, in one workspace.
func boardAgents(t *testing.T, d *Daemon, person string) {
	t.Helper()
	for _, q := range []sqltext.SQL{"INSERT INTO workspaces(id, name, folder, created_at) VALUES(91, 'shop', '/nowhere/shop', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(91, 91, 'bob', 'p1', 1)"} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.db.Exec("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(92, 91, 'kai', ?, 1)", person); err != nil {
		t.Fatal(err)
	}
}

// A member's device opens only a server of an agent whose session is theirs: their own agent's and their seat's of another person's
// agent, not that agent's own, nor one of an agent the board does not have. The owner's device opens each.
func TestPortOpensOnlyAServerOfAnAgentWhoseSessionIsTheViewers(t *testing.T) {
	d, m := startPort(t)
	owner, _ := pair(t, d, "air")
	kimKey, code := member(t, d, "Kim")
	kim := joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string)
	boardAgents(t, d, kimKey)
	seat, err := team.SeatFor(d.db, "a91", kimKey, 1)
	if err != nil {
		t.Fatal(err)
	}
	ports := map[string]int{}
	for i, agent := range []string{"a91", "a92", seat, "alice"} {
		ports[agent] = m.serve(7000+i, procload.ProcEnv{Agent: agent, Home: d.cfg.Home}, listen(t))
	}
	for _, agent := range []string{"a92", seat} {
		mustOpen(t, d, kim, ports[agent])
	}
	for _, agent := range []string{"a91", "alice"} {
		ws, status, says := openPort(d, kim, d.nodes.Self, ports[agent], "")
		if ws != nil {
			ws.Close()
		}
		if status != 403 || says != fmt.Sprintf("refused: the server on port %d is an agent's whose session is another person's", ports[agent]) {
			t.Errorf("Kim opening %s's server: %d %q", agent, status, says)
		}
	}
	for agent, port := range ports {
		if ws, status, says := openPort(d, owner, d.nodes.Self, port, ""); ws == nil {
			t.Errorf("the owner opening %s's server: %d %q", agent, status, says)
		} else {
			ws.Close()
		}
	}
}

// A /port refused after its upgrade (its device revoked, or the door closed, before the splice was bound) still sees a normal close,
// not a cut connection.
func TestPortRefusedAfterTheUpgradeClosesNormally(t *testing.T) {
	d, _ := startPort(t)
	revoked, id := pair(t, d, "air")
	if _, err := d.dev.Revoke(id); err != nil {
		t.Fatal(err)
	}
	live, _ := pair(t, d, "phone")
	for _, c := range []struct {
		name, token string
		l           *networkListener
	}{
		{"revoked device", revoked, &networkListener{conns: map[net.Conn]struct{}{}}},
		{"closed door", live, &networkListener{}},
	} {
		held := make(chan bool, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				close(held)
				return
			}
			closeWS := portpipe.Closer(ws)
			defer closeWS()
			_, ok := d.net.holdPort(c.l, r.Context(), ws, c.token, closeWS)
			held <- ok
		}))
		ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if ok, upgraded := <-held; !upgraded || ok {
			t.Fatalf("%s: upgraded %v, held %v", c.name, upgraded, ok)
		}
		if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ws.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
			t.Fatalf("%s: a refused hold cut the connection: %v", c.name, err)
		}
		ws.Close()
		srv.Close()
	}
}

// A server started after the last read of the sockets opens: the miss reads them again.
func TestPortReadsTheSocketsAgainOnAMiss(t *testing.T) {
	d, m := startPort(t)
	token, _ := pair(t, d, "air")
	time.Sleep(100 * time.Millisecond) // the first reads are in, without it
	ln := listen(t)
	go func() {
		if c, err := ln.Accept(); err == nil {
			_, _ = c.Write([]byte("hi"))
			c.Close()
		}
	}()
	port := m.serve(4243, procload.ProcEnv{Agent: "alice", Home: d.cfg.Home}, ln)
	ws := mustOpen(t, d, token, port)
	if _, b, err := ws.ReadMessage(); err != nil || string(b) != "hi" {
		t.Fatalf("%q %v", b, err)
	}
}

// Either end closing closes the other: the server's close ends the viewer's WebSocket, and the viewer's ends the server's connection.
func TestPortClosesBothEnds(t *testing.T) {
	d, m := startPort(t)
	token, _ := pair(t, d, "air")
	ln := listen(t)
	conns := make(chan net.Conn, 2)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns <- c
		}
	}()
	port := m.serve(4244, procload.ProcEnv{Agent: "alice", Home: d.cfg.Home}, ln)

	ws := mustOpen(t, d, token, port)
	(<-conns).Close()
	if err := ws.SetReadDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		t.Fatalf("the server closed, the viewer got %v", err)
	}

	ws = mustOpen(t, d, token, port)
	server := <-conns
	ws.Close()
	if err := server.SetReadDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("the viewer closed, the server got %v", err)
	}
}

// Another program listening on the port at the address the dial takes would answer instead: refused. One listening more generally
// beside an agent's specific socket is not: the agent's socket answers.
func TestPortRefusesAPortAnotherProgramShadows(t *testing.T) {
	d, m := startPort(t)
	token, _ := pair(t, d, "air")
	home := procload.ProcEnv{Agent: "alice", Home: d.cfg.Home}
	shadowed := m.serve(6000, home, listen(t))
	m.serveAt(6001, procload.ProcEnv{}, "127.0.0.1", shadowed)
	if ws, status, says := openPort(d, token, d.nodes.Self, shadowed, ""); ws != nil || status != 409 ||
		says != fmt.Sprintf("refused: another program also listens on port %d here and would answer instead", shadowed) {
		t.Fatalf("%d %q", status, says)
	}
	both := m.serve(6004, home, listen(t))
	m.serveAt(6005, procload.ProcEnv{}, "0.0.0.0", both)
	if ws, status, _ := openPort(d, token, d.nodes.Self, both, ""); ws != nil || status != 409 {
		t.Fatalf("both on 0.0.0.0: %d", status)
	}
	beside := m.serveAt(6002, home, "127.0.0.1", listen(t).Addr().(*net.TCPAddr).Port)
	m.serveAt(6003, procload.ProcEnv{}, "0.0.0.0", beside)
	m.serveAt(6006, home, "127.0.0.1", beside) // the agent's own worker on its socket
	m.mu.Lock()
	m.listen = append(m.listen, procload.Listener{PID: 6002, Addr: "::1", Port: beside}) // and its second address
	m.mu.Unlock()
	mustOpen(t, d, token, beside)
}
