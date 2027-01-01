package tick

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
)

// A session open through a CLI update is started again in its conversation once it is at rest: not in a turn, not over background work,
// once only, and not at all when that session has already given way to another.
func TestASessionOpenThroughACLIUpdateIsRestartedOnceItIsAtRest(t *testing.T) {
	tk, w := newWorld(t)
	setState(t, tk, "a", states.Running, 0)
	if err := sessionstate.Terminal(tk.Q, "a", "term-1", ""); err != nil {
		t.Fatal(err)
	}
	setState(t, tk, "a", states.Running, 0)
	w.idle, w.restartOK = true, true
	w.status = Status{SessionID: "s1"}
	c := &CLIRestarts{Ports: modePorts{}}
	owe := func(terminal string) {
		t.Helper()
		if err := db.OweCLIRestart(tk.Q, "a", terminal); err != nil {
			t.Fatal(err)
		}
	}
	sweep := func() bool {
		t.Helper()
		w.calls = nil
		if err := c.Sweep(tk, 0); err != nil {
			t.Fatal(err)
		}
		return w.did("restart a by daemon for  (cli_updated)")
	}
	owed := func() int {
		t.Helper()
		m, err := db.CLIRestartsOwed(tk.Q)
		if err != nil {
			t.Fatal(err)
		}
		return len(m)
	}
	owe("term-1")
	if sweep() {
		t.Fatal("restarted in a turn")
	}
	setState(t, tk, "a", states.Idle, 0)
	w.bgWork = true
	if sweep() {
		t.Fatal("restarted over background work")
	}
	w.bgWork, w.restartOK = false, false
	if !sweep() || owed() != 1 {
		t.Fatalf("a refused restart is not kept: %d %v", owed(), w.calls)
	}
	w.restartOK = true
	if !sweep() || owed() != 0 {
		t.Fatalf("not restarted: %d %v", owed(), w.calls)
	}
	if sweep() {
		t.Fatal("restarted twice")
	}
	owe("term-0")
	if sweep() || owed() != 0 {
		t.Fatal("restarted a session that started after the update")
	}
}
