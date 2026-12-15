package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/scheduler/loadgate"
)

// movingLaunch puts a cold wake on another account, as a wake past its prompt cache does when that account is a clear gain.
type movingLaunch struct{ fakeLaunch }

func (movingLaunch) Place(string, map[string]string, Asker) (string, string) { return "other-acct", "" }

// cpuLimited is a manager whose machine refuses a start at its CPU limit unless the start was passed, as placement does
// (loadgate.Gate.Passed), with a closed agent "a"; the load reads under the limit when the wake asks (it rose by the launch).
func cpuLimited(t *testing.T) (*Manager, *fakeDelivery, *fakeSpawn, map[string]bool) {
	t.Helper()
	m, d, _ := newManager(t)
	busy := loadgate.Busy("Mac mini is at its CPU limit")
	passed := map[string]bool{}
	m.LoadHeld = func(string) string { return "" }
	m.PassLoad = func(agent string) { passed[agent] = true }
	m.LoadPassed = func(agent string) bool { return passed[agent] }
	m.UnpassLoad = func(agent string) { delete(passed, agent) }
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	sp.refuse = func(agent string) string {
		if passed[agent] {
			return ""
		}
		return busy
	}
	d.tookPrompt = true
	_ = db.SetTerminal(m.Q, "a", "", "/wt")
	_ = db.SetClosed(m.Q, "a", "sess-1")
	return m, d, sp, passed
}

// The founder's message to a closed agent whose machine is at its CPU limit starts it and is typed: the wake decides it goes past the
// limit and placement reads only that pass. Also when the wake first moves the agent to another account, its prompt cache expired.
func TestAFoundersMessageStartsAClosedAgentAtTheCPULimit(t *testing.T) {
	for _, move := range []bool{false, true} {
		m, d, sp, passed := cpuLimited(t)
		if move {
			m.Launch = movingLaunch{}
		}
		d.waitingMsg = "look at this"
		d.head = &db.Request{ID: 9, TS: m.now(), Requester: actor.OwnerKey, Target: "a"}
		ok, said, err := m.WakeAgentLocked("a", WakeOpts{})
		if err != nil || !ok || len(d.told) != 1 || d.givenBack != 0 {
			t.Fatalf("move %v: %v %q %v, told %v, given back %d, starts %v", move, ok, said, err, d.told, d.givenBack, sp.cmds)
		}
		if moved, _, _ := db.LastEventTS(m.Q, "a", "moved_account"); move != (moved != 0) {
			t.Fatalf("move %v: moved_account at %d", move, moved)
		}
		if passed["a"] {
			t.Fatalf("move %v: the pass outlived the start, so the daemon's own holds let the agent past", move)
		}
	}
}

// A wake whose launch starts nothing gives back the message it took as its first prompt, so it is owed again; a hold at the machine's
// CPU limit is a wait, which counts no failure toward STALLED.
func TestAWakeThatStartsNothingGivesItsMessageBack(t *testing.T) {
	m, d, sp, passed := cpuLimited(t)
	d.waitingMsg = "hi"
	d.head = &db.Request{ID: 9, TS: m.now(), Requester: "lead", Target: "a"}
	m.LoadHeld = func(agent string) string {
		if passed[agent] {
			return ""
		}
		return loadgate.Busy("Mac mini is at its CPU limit")
	}
	if ok, _, err := m.WakeAgentLocked("a", WakeOpts{Force: true}); err != nil || ok || d.givenBack != 1 || len(d.told) != 0 {
		t.Fatalf("held at the limit: %v %v, given back %d, told %v", ok, err, d.givenBack, d.told)
	}
	var failed int
	_ = m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a' AND kind = 'wake_failed'").Scan(&failed)
	if row, _ := db.GetAgentState(m.Q, "a"); failed != 0 || row.Failures != 0 {
		t.Fatalf("a hold counted as failed: %d, %+v", failed, row)
	}
	sp.refuse = func(string) string { return "the terminal did not open" }
	// Given back after each attempt, the resume and then the fresh start, so each is handed the same message.
	if ok, _, _ := m.WakeAgentLocked("a", WakeOpts{Person: true}); ok || d.givenBack != 3 {
		t.Fatalf("a failed launch: %v, given back %d", ok, d.givenBack)
	}
	sp.refuse, m.LoadHeld = nil, func(string) string { return "" } // the machine calmed down
	if ok, said, err := m.WakeAgentLocked("a", WakeOpts{}); err != nil || !ok || len(d.told) != 1 {
		t.Fatalf("the next wake: %v %q %v, told %v", ok, said, err, d.told)
	}
}

// A parked agent's wake that continues its work goes past its machine's CPU limit and starts, with no failed wake.
func TestAContinuingWakeStartsAtTheCPULimit(t *testing.T) {
	m, d, sp, _ := cpuLimited(t)
	d.waitingMsg = "carry on"
	d.head = &db.Request{ID: 9, TS: m.now(), Requester: "lead", Target: "a"}
	if err := db.SetAgentState(m.Q, "a", states.Parked, 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(m.Q, "a", "restart_owed", db.KV{K: "by", V: "lead"}); err != nil {
		t.Fatal(err)
	}
	ok, said, err := m.WakeAgentLocked("a", WakeOpts{})
	var failed int
	_ = m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a' AND kind = 'wake_failed'").Scan(&failed)
	if err != nil || !ok || failed != 0 {
		t.Fatalf("%v %q %v, failed %d, starts %v", ok, said, err, failed, sp.cmds)
	}
}

// A session that read the wake's prompt and died before it came up never answered it: the message is given back, each attempt is handed
// it, and it is owed when the wake gives up.
func TestAMessageADeadSessionReadIsGivenBack(t *testing.T) {
	m, d, sp, _ := cpuLimited(t)
	d.waitingMsg = "hi"
	d.head = &db.Request{ID: 9, TS: m.now(), Requester: actor.OwnerKey, Target: "a"}
	sp.refuse = func(string) string { return "the session exited" }
	sp.readsPrompt = true
	if ok, _, _ := m.WakeAgentLocked("a", WakeOpts{Person: true}); ok || d.givenBack != 2 || len(d.told) != 0 || len(sp.cmds) != 2 {
		t.Fatalf("%v, given back %d, told %v, starts %d", ok, d.givenBack, d.told, len(sp.cmds))
	}
}
