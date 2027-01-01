package compose

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/pause"
	"github.com/handline/handline/go/taskboard/supervisor"
)

func TestStartWaitsForTheTerminalLock(t *testing.T) {
	p, home := rigWith(t, func(*Config) {})
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	held := lock.TakeTerminal(home, "bob")
	if held == nil {
		t.Fatal("could not hold terminal")
	}
	defer held.Release()
	ok, why, err := (controls{p: p, lc: lc}).Start(sessionrpc.Call{}, "bob", "", "")
	if err != nil || ok || !strings.Contains(why, lifecycle.TypingElsewhere) {
		t.Fatalf("start = %v %q %v", ok, why, err)
	}
}

type startLock struct{ onTake func() }

func (lock startLock) TakeTerminal(string) (func(), bool) { lock.onTake(); return func() {}, true }

func TestStartSeesTheTerminalOpenedBeforeItTookTheLock(t *testing.T) {
	ft := newFakeTerminals()
	p, lc, _, _ := wiredWith(t, ft)
	const agent = "bob"
	if err := sessiontest.Set(p.db, agent, states.Idle, 0, ""); err != nil {
		t.Fatal(err)
	}
	lc.Manager.Typing = startLock{onTake: func() {
		if err := sessionstate.Terminal(p.db, agent, "pane", ""); err != nil {
			t.Fatal(err)
		}
	}}
	ok, why, err := (controls{p: p, lc: lc}).Start(sessionrpc.Call{}, agent, "", "")
	if err != nil || !ok || !strings.Contains(why, "started already") || len(ft.opened) != 0 {
		t.Fatalf("start = %v %q %v, opened %v", ok, why, err, ft.opened)
	}
}

func TestForceStartPassesOnlyWorkACPULimitHolds(t *testing.T) {
	p, home := rigWith(t, func(*Config) {})
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	c := controls{p: p, lc: lc}
	var machine hold.List
	lc.Gate.Reasons = func(string) hold.List { return machine }
	if _, err := db.AddRequest(p.db, db.NewRequest{Requester: "x", Target: "bob", Body: "job", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	if ok, said, _ := c.ForceStart("bob"); ok || said != "Nothing holds bob back: it starts by itself." {
		t.Fatalf("nothing holds: %v %q", ok, said)
	}
	machine = hold.List{{Kind: hold.DeviceOffline, Name: "Mac mini", Cause: "it is offline"}}
	if ok, said, _ := c.ForceStart("bob"); ok || said != "A force start does not pass this: Mac mini is offline. It starts when its machine can take it." {
		t.Fatalf("a machine that cannot run it: %v %q", ok, said)
	}
	machine = hold.List{{Kind: hold.CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}}
	if ok, said, _ := c.ForceStart("carol"); ok || said != "Nothing to start: carol has no work waiting." {
		t.Fatalf("nothing waits for carol: %v %q", ok, said)
	}
	ok, said, err := c.ForceStart("bob")
	if err != nil || !ok || said != "Starting bob now, even though Mac mini is at its CPU limit." {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(lc.Gate.Held("bob")) > 0 || len(lc.Gate.Held("carol")) == 0 {
		t.Fatal("the pass is bob's alone")
	}
	var n int
	p.db.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'bob' AND kind = 'load_limit_passed'").Scan(&n)
	if n != 1 {
		t.Fatalf("the force start is not on the timeline: %d", n)
	}
	c.Unpass("bob")
	if len(lc.Gate.Held("bob")) == 0 {
		t.Fatal("a pass taken back still lets bob past")
	}
}

// The founder's pause, kept in the database, holds starts and the supervisor's messages through the gate, and a force start does not pass it.
func TestThePauseHoldsThroughTheGateAndAForceStartDoesNotPassIt(t *testing.T) {
	p, home := rigWith(t, func(*Config) {})
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	c := controls{p: p, lc: lc}
	if _, err := db.AddRequest(p.db, db.NewRequest{Requester: "x", Target: "bob", Body: "job", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	if len(lc.Gate.Held("bob")) > 0 || len(lc.Env.Paused()) > 0 {
		t.Fatal("held with no pause")
	}
	if _, err := pause.Set(p.db, time.Now(), 0); err != nil {
		t.Fatal(err)
	}
	if !lc.Gate.Held("bob").First().IsPause() || !lc.Env.Paused().First().IsPause() {
		t.Fatalf("the pause does not hold: %q %q", lc.Gate.Held("bob"), lc.Env.Paused())
	}
	if ok, said, _ := c.ForceStart("bob"); ok || !strings.Contains(said, "does not pass it") {
		t.Fatalf("a force start past the pause: %v %q", ok, said)
	}
	var n int
	p.db.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'load_limit_passed'").Scan(&n)
	if n != 0 {
		t.Fatal("a refused force start recorded a pass")
	}
	pause.Clear(p.db)
	if len(lc.Gate.Held("bob")) > 0 {
		t.Fatal("held after the pause ended")
	}
}

// A person's own wake passes its machine's CPU limit as a force start does; the daemon's or an agent's does not.
func TestAPersonsWakePassesTheCPULimit(t *testing.T) {
	p, home := rigWith(t, func(*Config) {})
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	c := controls{p: p, lc: lc}
	lc.Gate.Reasons = func(string) hold.List {
		return hold.List{{Kind: hold.CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}}
	}
	_, _, _ = c.Wake(sessionrpc.Call{By: "carol"}, "bob")
	if lc.Gate.Passed("bob") {
		t.Fatal("an agent's wake passed the CPU limit")
	}
	_, _, _ = c.Wake(sessionrpc.Call{Person: true, By: "founder"}, "bob")
	if !lc.Gate.Passed("bob") || len(lc.Gate.Held("bob")) > 0 {
		t.Fatal("a person's wake did not pass the CPU limit")
	}
}

// A wake the founder's message passes the CPU limit for passes it at the machine too, for that start alone.
func TestTheFoundersMessagePassesTheMachinesCPULimit(t *testing.T) {
	p, home := rigWith(t, func(*Config) {})
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	lc.Gate.Reasons = func(string) hold.List {
		return hold.List{{Kind: hold.CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}}
	}
	if err := sessionstate.Terminal(p.db, "bob", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(p.db, "bob", "sess-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddRequest(p.db, db.NewRequest{Requester: actor.OwnerKey, Target: "bob", Body: "look at this", Kind: "say"}); err != nil {
		t.Fatal(err)
	}
	var during []bool
	pass := lc.Manager.PassLoad
	lc.Manager.PassLoad = func(agent string) { pass(agent); during = append(during, lc.Gate.Passed(agent)) }
	_, _, _ = lc.Manager.WakeAgent("bob", lifecycle.WakeOpts{})
	if !slices.Equal(during, []bool{true}) {
		t.Fatalf("the founder's message did not pass bob's machine: %v", during)
	}
	if lc.Gate.Passed("bob") {
		t.Fatal("the wake's pass outlived its start")
	}
}
