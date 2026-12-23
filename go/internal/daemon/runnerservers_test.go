package daemon

import (
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/scheduler/procload"
)

// A server an agent starts in its session on a runner reaches the master by the runner's heartbeat, read by the runner's own tracker
// (ps and lsof): the master lists it for that agent, though a tracker of the master's own home does not count it.
func TestARunnerAgentsServerReachesTheMasterByItsHeartbeat(t *testing.T) {
	t.Parallel()
	master, node, home, _, r := masterWithRunnerAs(t, nil, func(c *runner.Config) { c.Waits.Sample = time.Second })
	rn, _ := master.nodes.Runner(node)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	handle, err := rn.Open("bob", home, "cd "+home)
	if err != nil {
		t.Fatal(err)
	}
	if err := rn.Keys(handle, "python3 -m http.server "+strconv.Itoa(port)+" --bind 127.0.0.1", pressEnter); err != nil {
		t.Fatal(err)
	}
	var got []procload.Server
	for end := time.Now().Add(hangWait); ; {
		r.Relisten(2 * procload.Every)
		if got = master.nodes.ServersOf("bob"); len(got) == 1 && got[0].Port == port {
			break
		}
		if time.Now().After(end) {
			rows, _ := rn.Screen(handle, 40, unstyled)
			t.Fatalf("the master lists %+v for bob; the pane: %q", got, rows)
		}
	}
	t.Logf("the master lists for bob, from the runner's heartbeat: %+v", got)
	if got[0].Addr != "127.0.0.1" || got[0].PID == 0 || got[0].Since == 0 {
		t.Fatalf("%+v", got[0])
	}
	own := &procload.Tracker{Home: master.cfg.Home}
	if err := own.Sample(time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if a, s, ok := own.ServerOn(port); ok {
		t.Fatalf("the master's own tracker counts it, as %s's: %+v", a, s)
	}
}

// portServeEnv makes the test binary an agent's dev server (testServer) listening at its address.
const portServeEnv = "HANDLINE_TEST_PORT_SERVE"

// A paired device opens a server an agent started in its session on a runner through the master's /port: the runner dials it and
// dials the master back, and a 30 MB body and a WebSocket echo pass.
func TestARunnerAgentsServerOpensThroughTheMaster(t *testing.T) {
	t.Parallel()
	master, node, home, _, r := masterWithRunnerAs(t, nil, func(c *runner.Config) { c.Waits.Sample = time.Second })
	viewer, _ := pair(t, master, "air")
	rn, _ := master.nodes.Runner(node)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	handle, err := rn.Open("bob", home, "cd "+home)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	serve := portServeEnv + "=127.0.0.1:" + strconv.Itoa(port) + " " + exe
	if err := rn.Keys(handle, serve, pressEnter); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(hangWait); ; {
		r.Relisten(2 * procload.Every)
		if got := master.nodes.ServersOf("bob"); len(got) == 1 && got[0].Port == port {
			break
		}
		if time.Now().After(end) {
			rows, _ := rn.Screen(handle, 40, unstyled)
			t.Fatalf("the runner never listed bob's server; the pane: %q", rows)
		}
	}
	carriesBigBodyAndWebSocket(t, func() *websocket.Conn {
		ws, status, says := openPort(master, viewer, node, port, "")
		if ws == nil {
			t.Fatalf("refused: %d %s", status, says)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	})
	free := listen(t)
	none := free.Addr().(*net.TCPAddr).Port
	free.Close()
	if ws, status, says := openPort(master, viewer, node, none, ""); ws != nil || status != 404 {
		t.Fatalf("a port no agent serves on the runner: %d %s", status, says)
	}
}
