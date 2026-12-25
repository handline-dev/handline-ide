package compose

import (
	"os"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/rpctest"
	"github.com/handline/handline/go/protocol/rpc"
)

type founder struct{}

func (founder) AgentOf(int) string         { return "" }
func (founder) FounderKeyOK(k string) bool { return k == "key" }

// call serves one connection and returns the replies to the calls given (after the hello).
func call(t *testing.T, srv *rpc.Server, calls ...string) []map[string]any {
	return rpctest.Call(t, srv, "key", calls...)
}

func (founder) SessionsReadable() error { return nil }

// The session methods prove a launch's pane with the daemon's own launcher, which reads the pane's process through the Term the daemon
// drives: here the pane opened for alice runs this test's parent, so this process is in it and that parent's own parent is not.
func TestSessionMethodsProveALaunchByThePaneTheDaemonOpened(t *testing.T) {
	ft := newFakeTerminals()
	p, lc, _, _ := wiredWith(t, ft)
	alice, bob := teamtest.Key(t, p.home, "alice"), teamtest.Key(t, p.home, "bob")
	lc.Launch.Ports.PaneAgent = func(h string) string { return map[string]string{"%7": alice}[h] } // no test reaches a real tmux
	ft.panePid = map[string]int{"%7": os.Getppid()}
	own := p.SessionRPC(cfgOf(p)).InOwnPane
	if own == nil || !own(alice, "%7", os.Getpid()) {
		t.Fatal("a process under the pane opened for alice is not in her pane")
	}
	if own(bob, "%7", os.Getpid()) || own(alice, "%8", os.Getpid()) || own(alice, "", os.Getpid()) {
		t.Error("another agent, another pane or no pane is taken for alice's own")
	}
	ft.panePid["%7"] = os.Getpid()
	if own(alice, "%7", os.Getppid()) {
		t.Error("a process above the pane's is taken for one in it")
	}
}
