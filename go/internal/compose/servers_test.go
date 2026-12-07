package compose

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/procload"
)

// An agent view's servers are this machine's tracker's and those its session's runner's heartbeat names, lowest port first.
func TestAViewsServersAddItsRunnersToThisMachines(t *testing.T) {
	p, _, _, home := wired(t)
	alice := teamtest.Key(t, home, "alice")
	reg := nodes.New(p.db, home)
	reg.Self = "m0"
	storetest.Exec(t, p.db, "INSERT INTO nodes(id, name, joined_at, working) VALUES('n1', 'box', 1, 1)")
	if _, err := p.db.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'n1', '%1', 1)", alice); err != nil {
		t.Fatal(err)
	}
	there := procload.Server{PID: 8, Port: 5173, Addr: "127.0.0.1", Command: "node vite"}
	reg.Hear("n1", runner.Beat{Sessions: []runner.BeatSession{{Agent: alice, Handle: "%1", Servers: []procload.Server{there}}}}, time.Now())
	here := procload.Server{PID: 3, Port: 8000}
	local := func(agent string) []procload.Server {
		if agent == alice {
			return []procload.Server{here}
		}
		return nil
	}
	if got := serversOf(Config{Nodes: reg, Servers: local})(alice); len(got) != 2 || got[0] != there || got[1] != here {
		t.Fatalf("%+v", got)
	}
	if got := serversOf(Config{Nodes: reg})("bob"); len(got) != 0 {
		t.Fatalf("bob: %+v", got)
	}
}
