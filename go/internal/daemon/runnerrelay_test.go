package daemon

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/internal/relay/relaytest"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
)

// direct is the direct path to a master, which a test takes down and brings back.
type direct struct {
	t    *testing.T
	addr string

	mu    sync.Mutex
	to    string
	ln    net.Listener
	conns []net.Conn
	hung  bool
}

func newDirect(t *testing.T) *direct {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &direct{t: t, addr: ln.Addr().String(), ln: ln}
	go p.serve(ln)
	t.Cleanup(p.down)
	return p
}

func (p *direct) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		to := p.to
		p.mu.Unlock()
		up, err := net.Dial("tcp", to)
		if err != nil {
			c.Close()
			continue
		}
		p.mu.Lock()
		p.conns = append(p.conns, c, up)
		p.mu.Unlock()
		go p.carry(up, c)
		go p.carry(c, up)
	}
}

func (p *direct) carry(to, from net.Conn) {
	defer to.Close()
	b := make([]byte, 1<<16)
	for {
		n, err := from.Read(b)
		if err != nil {
			return
		}
		p.mu.Lock()
		hung := p.hung
		p.mu.Unlock()
		if hung {
			continue
		}
		if _, err := to.Write(b[:n]); err != nil {
			return
		}
	}
}

// down ends every connection and refuses new ones.
func (p *direct) down() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ln.Close()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

func (p *direct) up() {
	p.t.Helper()
	ln, err := net.Listen("tcp", p.addr)
	if err != nil {
		p.t.Fatal(err)
	}
	p.mu.Lock()
	p.ln = ln
	p.mu.Unlock()
	go p.serve(ln)
}

// hang loses every byte from here on, its connections left open.
func (p *direct) hang() {
	p.mu.Lock()
	p.hung = true
	p.mu.Unlock()
}

// placedOnRelay is m, home's join, with its place on the relay, as its runner's first link leaves it.
func placedOnRelay(t *testing.T, home string, m joined.Master) joined.Master {
	t.Helper()
	pub, err := hlclient.EncPub(home)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := hlclient.DialMasterAny(m.Addrs, m.Fingerprint, m.Signer)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	c := &wsClient{t: t, ws: ws}
	c.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"hl/1","protocol":1,"token":"` + m.Token + `"}}`)
	r := c.ask(`{"jsonrpc":"2.0","id":2,"method":"device.relay","params":{"enc_pub":"` + pub + `","renew":true,"request_id":"r"}}`)
	res, _ := r["result"].(map[string]any)
	place, _ := res["relay"].(map[string]any)
	if err := hlclient.KeepRelay(home, m.Token, place); err != nil || place == nil {
		t.Fatalf("no place on the relay: %v %v", r, err)
	}
	m, _ = joined.Of(home)
	return m
}

// relayedRunner is a runner of home not started yet, of a master set as set says that it reaches at path, over relay, and on a direct
// path found as punch says; logged is how many lines of its log hold s.
func relayedRunner(t *testing.T, punch holepunch.Settings, set ...func(*Config)) (path *direct, start func(runner.Waits) *runner.Runner,
	token, door, home string, logged func(s string) int, relay *relaytest.Relay) {
	t.Helper()
	path = newDirect(t)
	d, as := startSignedIn(t, append([]func(*Config){func(c *Config) { c.Advertise, c.Punch = path.addr, punch }}, set...)...)
	path.mu.Lock()
	path.to = networkAddr(d)
	path.mu.Unlock()
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	var m joined.Master
	var node string
	home, node, m = joinRunner(t, d)
	shareDevice(t, d, node)
	m = placedOnRelay(t, home, m)
	if m.First() != path.addr || len(m.Keys) == 0 {
		t.Fatalf("joined %+v, want it at %s with a place on the relay", m, path.addr)
	}
	port, err := cluster.FreePort()
	if err != nil {
		t.Fatal(err)
	}
	door = fmt.Sprintf("127.0.0.1:%d", port)
	var mu sync.Mutex
	var lines []string
	logged = func(s string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, l := range lines {
			if strings.Contains(l, s) {
				n++
			}
		}
		return n
	}
	start = func(w runner.Waits) *runner.Runner {
		t.Helper()
		_, port, _ := net.SplitHostPort(door)
		r, err := runner.Start(runner.Config{Home: home, Sha: d.nodes.Version, Master: m, Listen: ":" + port, Waits: w, Auth: fakeAuth{}, Punch: punch,
			Log: func(f string, a ...any) {
				mu.Lock()
				defer mu.Unlock()
				lines = append(lines, fmt.Sprintf(f, a...))
			}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
		return r
	}
	t.Cleanup(func() {
		if t.Failed() {
			mu.Lock()
			defer mu.Unlock()
			t.Log("the runner's log:\n" + strings.Join(lines, "\n"))
		}
	})
	return path, start, m.Token, door, home, logged, as.Relay
}

// noPath finds no direct path.
var noPath = holepunch.Settings{NoAddress: true}

const overRelay, overDirect = "linked to the main computer over the relay", "linked to the main computer at"

// A runner linked over the relay has its machine's app reach the master's /rpc at its own door, and goes back to the direct path once
// the master answers there: the app's connection ends, and the door takes no more.
func TestARunnersAppReachesTheMasterOverTheRelayUntilTheDirectPathIsBack(t *testing.T) {
	t.Parallel()
	path, start, token, door, _, logged, _ := relayedRunner(t, noPath)
	path.down()
	start(runner.Waits{AskDirect: 300 * time.Millisecond})
	waitTrue(t, "the runner never linked over the relay", hangWait, func() bool { return logged(overRelay) == 1 })

	ws, resp, err := websocket.DefaultDialer.Dial("ws://"+door+"/rpc", http.Header{"Origin": {"http://" + door}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	defer ws.Close()
	c := &wsClient{t: t, ws: ws}
	if r := c.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"app/1","protocol":1,"token":"` + token + `"}}`); r["result"] == nil {
		t.Fatalf("hello at the door: %v", r)
	}

	path.up()
	waitTrue(t, "the runner never went back to the direct path", hangWait, func() bool { return logged(overDirect) == 1 })
	_ = ws.SetReadDeadline(time.Now().Add(hangWait))
	for err = nil; err == nil; {
		_, _, err = ws.ReadMessage()
	}
	if ne := (net.Error)(nil); errors.As(err, &ne) && ne.Timeout() {
		t.Fatal("the app's connection over the relay stayed once the runner's link was direct")
	}
	nc, err := net.Dial("tcp", door)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	_ = nc.SetReadDeadline(time.Now().Add(5 * time.Second)) // the master's own door would end a silent connection too, later
	if n, err := nc.Read(make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("the door took a connection while the link is direct: %d %v", n, err)
	}
}

func TestAMasterAwayForAMomentIsMetAgainOnTheDirectPath(t *testing.T) {
	t.Parallel()
	path, start, _, _, _, logged, _ := relayedRunner(t, noPath)
	start(runner.Waits{})
	waitTrue(t, "the runner never linked", hangWait, func() bool { return logged(overDirect) == 1 })
	path.down()
	waitTrue(t, "the runner did not dial again", hangWait, func() bool { return logged("again in") >= 2 }) // one dial while it is away
	path.up()
	waitTrue(t, "the runner never linked again", hangWait, func() bool { return logged(overDirect) == 2 })
	if n := logged(overRelay); n != 0 {
		t.Fatalf("it linked over the relay %d times", n)
	}
}

func TestALinkWhoseHeartbeatIsNotAnsweredEnds(t *testing.T) {
	t.Parallel()
	path, start, _, _, _, logged, _ := relayedRunner(t, noPath)
	r := start(runner.Waits{Beat: 2 * time.Second})
	waitTrue(t, "the runner never linked", hangWait, func() bool { return logged(overDirect) == 1 })
	path.hang()
	if err := r.SendBeat(); err == nil {
		t.Fatal("a heartbeat was answered over a path that loses every byte")
	}
	waitTrue(t, "the link stays", hangWait, func() bool { return logged("ended:") == 1 })
	path.down() // the dial that hangs there ends
}

// A runner linked over the relay pulls nothing of the board's copy, where every byte is counted; once its link is direct it pulls it.
func TestARelayedRunnerPullsNoCopyOfTheBoard(t *testing.T) {
	t.Parallel()
	path, start, _, _, home, logged, _ := relayedRunner(t, noPath, func(c *Config) { c.BoardCopy = true })
	path.down()
	r := start(runner.Waits{AskDirect: 300 * time.Millisecond})
	waitTrue(t, "the runner never linked over the relay", hangWait, func() bool { return logged(overRelay) == 1 })
	if err := r.Pull(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * runner.MirrorEvery) // its own pulls, every MirrorEvery, find the link relayed too
	if files, err := boardcopy.List(boardcopy.Dir(home)); err != nil || len(files) != 0 {
		t.Fatalf("a runner linked over the relay pulled %d files of the copy", len(files))
	}
	path.up()
	waitTrue(t, "the runner never went back to the direct path", hangWait, func() bool { return logged(overDirect) == 1 })
	waitTrue(t, "the runner never pulled the copy on the direct path", hangWait, func() bool {
		files, _ := boardcopy.List(boardcopy.Dir(home))
		return len(files) > 0
	})
}
