package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/hold"
)

// fakeRunners: wait says what WaitFor answers for box.
type fakeRunners struct {
	wait    func() string
	gone    string // what Gone says of box: it cannot be asked to end a session
	dropped []string
}

func (f *fakeRunners) Gone(node string) string {
	if node != "box" {
		return ""
	}
	return f.gone
}
func (f *fakeRunners) DropSession(agent, node string) error {
	f.dropped = append(f.dropped, agent+"@"+node)
	return nil
}

func (f *fakeRunners) WaitFor(_, node string) string {
	if node != "box" || f.wait == nil {
		return ""
	}
	return f.wait()
}
func (*fakeRunners) NodeName(node string) string {
	if node == "" {
		return "Mac mini"
	}
	return map[string]string{"box": "MacBook Air"}[node]
}

// closedOnRunner is agent a, closed with its terminal on runner box and a message waiting: the tick wakes it.
func closedOnRunner(t *testing.T) (*Manager, *fakeRunners, *fakeTerm, *fakeSpawn) {
	t.Helper()
	m, d, tm := newManager(t)
	r := &fakeRunners{}
	m.Runners = r
	d.waitingMsg, d.tookPrompt = "hello", true // a start here takes its prompt; the runner's launch never does (fakeTerm)
	_ = sessionstate.Terminal(m.Q, "a", "box:%3", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	_ = sessiontest.Set(m.Q, "a", states.Queued, 0, "")
	sayTo(t, m.Q, "a", "hello")
	row, _ := db.GetAgentState(m.Q, "a")
	if kind, _, err := m.StartOrWakeNeeded("a", row); err != nil || kind != "wake" {
		t.Fatalf("the waiting message wakes it: %q %v", kind, err)
	}
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	return m, r, tm, sp
}

// assertWaited fails t unless the wake waited for box: nothing launched there or here, no stall counted, its conversation kept.
func assertWaited(t *testing.T, m *Manager, tm *fakeTerm, sp *fakeSpawn, said, reason string, typed int) {
	t.Helper()
	if !strings.Contains(said, "waiting for MacBook Air") || !strings.HasSuffix(said, reason) {
		t.Fatalf("said %q", said)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if len(tm.relaunched) != typed || len(sp.startedIn) != 0 || row.StopTries != 0 || row.ResumeSession.String != "sess-1" {
		t.Fatalf("nothing more launched or counted: %v %v %+v", tm.relaunched, sp.startedIn, row)
	}
	if h, _ := db.Terminal(m.Q, "a"); h != "box:%3" {
		t.Fatalf("its terminal there is kept: %q", h)
	}
}

// A closed agent whose runner cannot start it (offline, none of its accounts there) is waited for: nothing typed there,
// nothing started here.
func TestAClosedAgentOnARunnerThatCannotTakeItWaitsForIt(t *testing.T) {
	for why, reason := range map[string]string{
		"it is offline":                        "it is offline",
		"none of its accounts can start there": "none of its accounts can start there",
	} {
		m, r, tm, sp := closedOnRunner(t)
		r.wait = func() string { return why }
		ok, said, err := m.WakeAgent("a", WakeOpts{})
		if err != nil || ok {
			t.Fatalf("%s: %v %q %v", why, ok, said, err)
		}
		assertWaited(t, m, tm, sp, said, reason, 0)
	}
}

// A launch the runner did not take, and the runner cannot start the agent now (its account not logged in there), waits for it: no start
// here.
func TestALaunchTheRunnerDidNotTakeWaitsForIt(t *testing.T) {
	m, r, tm, sp := closedOnRunner(t)
	r.wait = func() string {
		if len(tm.relaunched) == 0 {
			return ""
		}
		return "none of its accounts can start there"
	}
	ok, said, err := m.WakeAgent("a", WakeOpts{})
	if err != nil || ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	assertWaited(t, m, tm, sp, said, "none of its accounts can start there", 1)
	if _, _, ok, _ := db.LastEvent(m.Q, "a", "wake_dropped"); !ok {
		t.Fatal("the slot this wake held is given back")
	}
}

// A pane gone on a runner that can still start the agent is forgotten and the same attempt runs in a new terminal.
func TestAGonePaneOnAGoodRunnerIsReopened(t *testing.T) {
	m, _, tm, sp := closedOnRunner(t)
	tm.notTaken = "could not type into %3: no server running on /tmp/tmux-1/x"
	if ok, said, err := m.WakeAgent("a", WakeOpts{}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(sp.startedIn) != 1 || strings.Contains(sp.cmds[0], "--resume") { // its cache is past, so it starts from the handoff
		t.Fatalf("started in a new terminal: %v %v", sp.startedIn, sp.cmds)
	}
}

// An open session on a runner gone silent is left alone: its turn may come back, and the reclaim decides.
func TestAnOpenSessionOnASilentRunnerIsLeftAlone(t *testing.T) {
	m, _, _ := newManager(t)
	m.Runners = &fakeRunners{wait: func() string { return "it is offline" }}
	_ = sessionstate.Terminal(m.Q, "a", "box:%3", "/wt")
	_ = sessiontest.Set(m.Q, "a", states.Running, 0, "")
	row, _ := db.GetAgentState(m.Q, "a")
	if kind, _, _ := m.StartOrWakeNeeded("a", row); kind != "" {
		t.Fatalf("an open session is neither woken nor started: %q", kind)
	}
	if h, _ := db.Terminal(m.Q, "a"); h != "box:%3" {
		t.Fatalf("left: %q", h)
	}
}

// A restart owed on an agent whose runner Mac cannot start it says so beside the agent, with the Mac's reason, not that a restart is
// under way; once the Mac can start it, it says restarting again.
func TestARestartWaitingForItsRunnerSaysWhatItWaitsFor(t *testing.T) {
	m, r, _, _ := closedOnRunner(t)
	if _, err := db.AddEvent(m.Q, "a", RestartOwedKind, db.KV{K: "by", V: "human"}, db.KV{K: "fresh", V: false}); err != nil {
		t.Fatal(err)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	r.wait = func() string { return "it is not answering: reopen Handline on it" }
	note, err := m.RestartRetryNote("a", row)
	if err != nil || note != "waiting for MacBook Air, which has its conversation: it is not answering: reopen Handline on it" {
		t.Fatalf("%q %v", note, err)
	}
	r.wait = nil
	if note, _ := m.RestartRetryNote("a", row); note != "restarting" {
		t.Fatalf("%q", note)
	}
}

const notFresh = false

// reopen makes agent a's session live again, its terminal still on the runner.
func reopen(t *testing.T, m *Manager, state string) {
	t.Helper()
	if err := sessionstate.Up(m.Q, "a"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Set(m.Q, "a", state, 0, ""); err != nil {
		t.Fatal(err)
	}
}

// A restart on an agent whose runner is offline forgets that session, starts fresh where placement puts it, and lets go of
// the machine its task kept; the runner is not asked to close a pane it cannot reach.
func TestARestartOfASessionOnAGoneRunnerStartsFreshElsewhere(t *testing.T) {
	for _, gone := range []string{"offline"} {
		m, r, tm, sp := closedOnRunner(t)
		r.gone = gone
		reopen(t, m, states.Running)
		ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true, Force: true})
		if err != nil || !ok {
			t.Fatalf("%s: %v %q %v", gone, ok, said, err)
		}
		if len(r.dropped) != 1 || r.dropped[0] != "a@box" || len(tm.relaunched) != 0 || len(sp.startedIn) != 1 || strings.Contains(sp.cmds[0], "--resume") {
			t.Fatalf("%s: dropped %v, started %v %v", gone, r.dropped, sp.startedIn, sp.cmds)
		}
		if _, _, ok, _ := db.LastEvent(m.Q, "a", "terminal_gone"); !ok {
			t.Fatalf("%s: the forgotten terminal is told", gone)
		}
	}
}

// The task such a restart lets go of is pinned at the copy the main computer holds, so its next session starts there.
func TestARestartOffAGoneRunnerPinsTheTaskAtItsCopy(t *testing.T) {
	m, r, _, _ := closedOnRunner(t)
	r.gone = "offline"
	reopen(t, m, states.Running)
	task, err := db.NewTask(m.Q, "work", "a", "boss", 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Q.Exec("UPDATE tasks SET sent_at = 1, device = 'box' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	const inHand = true
	if err := db.SetCurrentTask(m.Q, "a", task, inHand); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(m.Q, task); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(m.Q, task, 0, "copied", "/repo", 1); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true, Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	var sha string
	if err := m.Q.QueryRow("SELECT sha FROM task_refs WHERE task = ? AND claim = 0 AND closed_at IS NOT NULL", task).Scan(&sha); err != nil || sha != "copied" {
		t.Fatalf("the old claim closed at %q: %v", sha, err)
	}
}

// A hung turn's heal does the same.
func TestAHealOfAHungSessionOnAGoneRunnerStartsFreshElsewhere(t *testing.T) {
	m, r, _, sp := closedOnRunner(t)
	r.gone = "offline"
	reopen(t, m, states.Running)
	ok, said, err := m.RestartHung("a", SessionStatus{SessionID: "sess-1"}, notFresh, "the daemon", "heal")
	if err != nil || !ok || len(r.dropped) != 1 || len(sp.startedIn) != 1 {
		t.Fatalf("%v %q %v: %v %v", ok, said, err, r.dropped, sp.startedIn)
	}
}

// Work for an idle agent that holds no task is not typed into a session on a gone runner: the session is forgotten and closed, and the wake
// starts a new one.
func TestWorkForAnAgentOnAGoneRunnerIsNotTypedIntoItsSession(t *testing.T) {
	m, r, _, _ := closedOnRunner(t)
	r.gone = "offline"
	reopen(t, m, states.Idle)
	row, _ := db.GetAgentState(m.Q, "a")
	tried, closed, err := m.ColdBeforeTyping("a", row, m.now(), SessionStatus{SessionID: "sess-1"})
	if err != nil || !tried || !closed || len(r.dropped) != 1 {
		t.Fatalf("%v %v %v %v", tried, closed, err, r.dropped)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); !row.Closed() {
		t.Fatalf("closed: %+v", row)
	}
}

// A closed agent whose machine cannot take it is waited for without a word written, however often it is asked, and starts once it can.
func TestAWakeItsMachineCannotTakeWritesNothingUntilItCan(t *testing.T) {
	m, d, _ := newManager(t)
	d.waitingMsg, d.tookPrompt = "hello", true
	check(sessionstate.Terminal(m.Q, "a", "", "/wt"))
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	check(sessiontest.Set(m.Q, "a", states.Queued, 0, ""))
	sayTo(t, m.Q, "a", "hello")
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	held := macDown
	m.Refuses = func(string) hold.Reason { return held }
	events := func() (n int) {
		if err := m.Q.QueryRow("SELECT COUNT(*) FROM events").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := events()
	for _, o := range []WakeOpts{{}, {}, {Force: true}, {Force: true, Person: true}} {
		if ok, said, err := m.WakeAgent("a", o); err != nil || ok || said != macDown.Text() {
			t.Fatalf("%v %q %v", ok, said, err)
		}
	}
	if row, _ := db.GetAgentState(m.Q, "a"); events() != before || row.StopTries != 0 || len(sp.startedIn) != 0 {
		t.Fatalf("a wait only reads: %d events, then %d; %+v %v", before, events(), row, sp.startedIn)
	}
	held = hold.Reason{}
	if ok, said, err := m.WakeAgent("a", WakeOpts{}); err != nil || !ok || len(sp.startedIn) != 1 {
		t.Fatalf("%v %q %v; %v", ok, said, err, sp.startedIn)
	}
}
