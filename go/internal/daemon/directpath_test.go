package daemon

import (
	"net/http"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/internal/runner"
)

const overPath = "linked to the main computer on a direct path"

// A runner whose master's doors do not answer finds a direct path through the relay, links on it and leaves the relay; on it the board's
// copy is pulled and the app here reaches the master, as on the same network.
func TestARunnerOnAnotherNetworkLinksOnADirectPathAndLeavesTheRelay(t *testing.T) {
	t.Parallel()
	path, start, token, door, home, logged, rl := relayedRunner(t, holepunch.Settings{Loopback: true}, func(c *Config) { c.BoardCopy = true })
	path.down()
	r := start(runner.Waits{})
	waitTrue(t, "the runner never linked on a direct path", hangWait, func() bool { return logged(overPath) == 1 })
	if n := logged(overRelay); n != 0 {
		t.Fatalf("it linked over the relay %d times", n)
	}
	k, _ := accountsrv.Load(home)
	waitTrue(t, "the runner stayed on the relay", hangWait, func() bool { return !rl.Has(k.Device) })

	if err := r.Pull(); err != nil {
		t.Fatal(err)
	}
	waitTrue(t, "no copy of the board was pulled on the direct path", hangWait, func() bool {
		files, _ := boardcopy.List(boardcopy.Dir(home))
		return len(files) > 0
	})
	ws, resp, err := websocket.DefaultDialer.Dial("ws://"+door+"/rpc", http.Header{"Origin": {"http://" + door}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	defer ws.Close()
	c := &wsClient{t: t, ws: ws}
	if r := c.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"app/1","protocol":1,"token":"` + token + `"}}`); r["result"] == nil {
		t.Fatalf("hello at the runner's door: %v", r)
	}
	if n := logged(overRelay); n != 0 {
		t.Fatalf("it linked over the relay %d times", n)
	}
}

// A path that is not found, here for the master's side having no address after the offers crossed, leaves the runner on the relay,
// where its link and heartbeats go on.
func TestARunnerWithNoDirectPathStaysOnTheRelay(t *testing.T) {
	t.Parallel()
	path, start, _, _, _, logged, _ := relayedRunner(t, holepunch.Settings{Loopback: true}, func(c *Config) { c.Punch = noPath })
	path.down()
	r := start(runner.Waits{})
	waitTrue(t, "the runner never linked over the relay", hangWait, func() bool { return logged(overRelay) == 1 })
	if logged("no direct path") == 0 || logged(overPath) != 0 {
		t.Fatalf("no failed path logged before the relay: %d on a path", logged(overPath))
	}
	if err := r.SendBeat(); err != nil {
		t.Fatalf("a heartbeat over the relay: %v", err)
	}
}
