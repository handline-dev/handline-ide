package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrefs"
)

// fakeRunners: wait says what WaitFor answers for box.
type fakeRunners struct {
	wait    func() string
	off     bool   // box is set to Off: no wake waits for it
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
func (f *fakeRunners) IsOff(_, node string) bool { return node == "box" && f.off }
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
	db.SetTerminal(m.Q, "a", "box:%3", "/wt")
	db.SetClosed(m.Q, "a", "sess-1")
	db.SetAgentState(m.Q, "a", states.Queued, 0, "")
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

// A closed agent whose runner cannot start it (set to Off, offline, none of its accounts there) is waited for: nothing typed there,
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
	db.SetTerminal(m.Q, "a", "box:%3", "/wt")
	db.SetAgentState(m.Q, "a", states.Running, 0, "")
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

// A closed agent whose terminal is on a runner set to Off is not waited for: it starts fresh where placement puts it, and the old
// conversation is left unresumed. The same agent waits when that runner is only offline.
func TestAClosedAgentOnARunnerSetToOffStartsFreshElsewhere(t *testing.T) {
	m, r, tm, sp := closedOnRunner(t)
	r.off = true
	ok, said, err := m.WakeAgent("a", WakeOpts{})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 0 || len(sp.startedIn) != 1 || strings.Contains(sp.cmds[0], "--resume") {
		t.Fatalf("started fresh here, not resumed on box: %v %v %v", tm.relaunched, sp.startedIn, sp.cmds)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.ResumeSession.String == "sess-1" {
		t.Fatalf("the old conversation is let go: %+v", row)
	}
}

func TestAClosedAgentWithAnAssignedTaskWaitsOnItsOffRunner(t *testing.T) {
	m, r, tm, sp := closedOnRunner(t)
	r.off = true
	check(db.SetAgentState(m.Q, "a", states.Idle, 0, ""))
	_, err := m.Q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a', 'p1', 0, 'box')")
	check(err)
	const taskCurrent = true
	check(db.SetCurrentTask(m.Q, "a", 1, taskCurrent))
	ok, said, err := m.WakeAgent("a", WakeOpts{})
	if err != nil || ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	assertWaited(t, m, tm, sp, said, "it is set to Off", 0)
}

// With no other machine to take it, an agent whose runner is set to Off waits for it, its terminal and conversation kept.
func TestAClosedAgentOnTheOnlyMachineSetToOffWaitsForIt(t *testing.T) {
	m, r, tm, sp := closedOnRunner(t)
	r.wait = func() string { return "it is set to Off" }
	ok, said, err := m.WakeAgent("a", WakeOpts{})
	if err != nil || ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	assertWaited(t, m, tm, sp, said, "it is set to Off", 0)
}

const notFresh = false

// reopen makes agent a's session live again, its terminal still on the runner.
func reopen(t *testing.T, m *Manager, state string) {
	t.Helper()
	if err := db.ClearClosed(m.Q, "a"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAgentState(m.Q, "a", state, 0, ""); err != nil {
		t.Fatal(err)
	}
}

// A restart on an agent whose runner is offline or set to Off forgets that session, starts fresh where placement puts it, and lets go of
// the machine its task kept; the runner is not asked to close a pane it cannot reach.
func TestARestartOfASessionOnAGoneRunnerStartsFreshElsewhere(t *testing.T) {
	for _, gone := range []string{"offline", "set to Off"} {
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
	if row, _ := db.GetAgentState(m.Q, "a"); !isClosed(row) {
		t.Fatalf("closed: %+v", row)
	}
}
