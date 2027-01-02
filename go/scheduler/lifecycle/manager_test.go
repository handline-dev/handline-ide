package lifecycle

import (
	"fmt"
	"github.com/handline/handline/go/agentctl/verdict"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/taskboard/supervisor"
)

type fakeDelivery struct {
	subagents string // SubagentWait's answer
	Delivery
	q             db.Q
	prompt        string
	idle          int64
	waitingMsg    string
	tookPrompt    bool
	drawn         bool // SessionStillDrawn's answer
	screenUnknown bool
	told          []string // the session each waiting message was recorded as told to
	givenBack     int      // waiting messages given back by a wake no session took them in
	head          *db.Request
	forgotten     *supervisor.Forgotten
	headOnce      bool   // the head is gone after it has been read once: what was waiting is answered mid-wake
	owesNothing   bool   // BgOwesNothing: no request, ask or task waits on its background work
	bgSince       int64  // BgSince: the current stretch of background work began, 0 for none
	branchWait    string // BranchWait's answer
}

func (f *fakeDelivery) BgHolds(db.Q, string, int64) (bool, error) { return false, nil }
func (f *fakeDelivery) BgOwesNothing(db.Q, string) (bool, error)  { return f.owesNothing, nil }
func (f *fakeDelivery) BgSince(db.Q, string) (int64, bool, error) {
	return f.bgSince, f.bgSince != 0, nil
}
func (f *fakeDelivery) SubagentWait(string, int64) string           { return f.subagents }
func (f *fakeDelivery) BgMayStop(db.Q, string, int64) (bool, error) { return false, nil }
func (f *fakeDelivery) IdleSince(db.Q, string) (int64, bool, error) { return f.idle, f.idle != 0, nil }
func (f *fakeDelivery) EffectiveHead(db.Q, string) (*db.Request, error) {
	h := f.head
	if f.headOnce {
		f.head = nil
	}
	return h, nil
}
func (f *fakeDelivery) HeadTaskBlocked(q db.Q, agent string, head *db.Request) (bool, error) {
	return db.HeadTaskBlocked(q, agent, head)
}
func (f *fakeDelivery) SessionStillDrawn(string) bool             { return f.drawn }
func (f *fakeDelivery) SessionOnScreen(string) (bool, bool)       { return f.drawn, !f.screenUnknown }
func (f *fakeDelivery) SessionChanged(db.Q, string) (bool, error) { return false, nil }
func (f *fakeDelivery) ForgottenResolve(db.Q, string, *db.AgentState, int64) (*supervisor.Forgotten, error) {
	return f.forgotten, nil
}
func (f *fakeDelivery) SelectWake(q db.Q, agent string) (*supervisor.WakeSelection, error) {
	if f.waitingMsg == "" {
		return nil, nil
	}
	rid, err := db.AddRequest(q, db.NewRequest{Requester: "boss", Target: agent, Body: f.waitingMsg, Kind: "say"})
	if err != nil {
		return nil, err
	}
	row, err := db.GetRequest(q, rid)
	return &supervisor.WakeSelection{Request: row}, err
}
func (f *fakeDelivery) WakeText(db.Q, string, *supervisor.WakeSelection) (string, error) {
	return f.waitingMsg, nil
}
func (f *fakeDelivery) WaitForSession(agent string, _ int, prompt string) bool {
	if f.tookPrompt {
		if data, err := os.ReadFile(prompt); err == nil {
			f.prompt = string(data)
		}
		sessiontest.TakeWake(f.q, agent, prompt, "fake", "", "a1")
	}
	return f.tookPrompt
}
func (f *fakeDelivery) RecordWakeTold(q db.Q, agent string, request int64, session string) error {
	if f.waitingMsg != "" {
		f.told = append(f.told, session)
	}
	if request == 0 {
		return nil
	}
	if err := db.SetCursor(q, "notify:"+agent, request); err != nil {
		return err
	}
	return db.SetNotifiedSession(q, agent, session)
}
func (f *fakeDelivery) WakeShown(db.Q, int64, string, string) (bool, error) {
	return false, nil
}

// fakeHandoff: ctx is the session's context size, 0 for none read.
type fakeHandoff struct {
	HandoffPort
	ctx  int64
	full bool
}

func (fakeHandoff) AnsweredTurn(db.Q, string) bool { return false }
func (fakeHandoff) CaptureForEnd(db.Q, string, string) (string, []string, int64, error) {
	return "record", nil, 0, nil
}
func (fakeHandoff) Keep(q db.Q, agent, text string, _ int64) error {
	return db.SetHandoff(q, agent, text)
}
func (fakeHandoff) Flush(string) error                            { return nil }
func (fakeHandoff) Record(db.Q, string, string) ([]string, error) { return nil, nil }
func (fakeHandoff) ClearNote(db.Q, string)                        {}
func (fakeHandoff) Archive(db.Q, string, string) error            { return nil }
func (fakeHandoff) CacheClock(db.Q, string, string) (int64, int64, bool, bool) {
	return 0, 0, false, false
}
func (f fakeHandoff) ContextUsed(db.Q, string, string) (int64, bool)      { return f.ctx, f.ctx != 0 }
func (f fakeHandoff) ContextFull(db.Q, string, string) bool               { return f.full }
func (fakeHandoff) PreviousSession(db.Q, string, string) (string, string) { return "s0", "/t/s0.jsonl" }
func (fakeHandoff) RequestLine(db.Q, string) string                       { return "Your request: none." }

type fakeTerm struct {
	Terminal
	relaunched []string
	busy       bool
	launchOK   bool
	failResume bool // a resume never starts, a fresh start does as launchOK says
	closedPane bool
	dialog     *term.Blocker // what DialogUp sees
	bgWork     string        // what BackgroundWork says runs
	notTaken   string        // why a launch that did not start says so; "" is "nothing started"
	onRelaunch func()        // changes the decision while a launch is being tried
}

func (*fakeTerm) Available() bool                        { return true }
func (f *fakeTerm) WaitIdle(string) bool                 { return !f.busy }
func (*fakeTerm) WaitDrawn(string) bool                  { return true }
func (*fakeTerm) ScreenBlocker(string) *term.Blocker     { return nil }
func (f *fakeTerm) BackgroundWork(string) (string, bool) { return f.bgWork, true }
func (f *fakeTerm) DialogUp(string) *term.Blocker        { return f.dialog }
func (*fakeTerm) TrustPromptShowing(string) bool         { return false }
func (*fakeTerm) DriverScope() func()                    { return func() {} }
func (f *fakeTerm) CloseTerminal(string) (bool, string) {
	f.closedPane, f.busy = true, false
	return true, ""
}
func (f *fakeTerm) Relaunch(_, cmd string, started func() bool) (bool, string) {
	f.relaunched = append(f.relaunched, cmd)
	if f.onRelaunch != nil {
		f.onRelaunch()
	}
	if f.failResume && strings.Contains(cmd, "--resume") {
		return false, "the resume did not start"
	}
	if f.launchOK && started() {
		return true, ""
	}
	if f.notTaken != "" {
		return false, f.notTaken
	}
	return false, "nothing started"
}

type fakeLaunch struct {
	Launch
	signedOut map[string]bool
}

func (f fakeLaunch) SignedOut(_, acct string) string {
	if f.signedOut[acct] {
		return acct + " is not logged in"
	}
	return ""
}

func (fakeLaunch) FullWait(string, string) *WakeWait                         { return nil }
func (fakeLaunch) LimitChoices(string, map[string]string, bool) LimitChoices { return LimitChoices{} }
func (fakeLaunch) ManualSplit(string) bool                                   { return false }
func (fakeLaunch) AccountUsage(string) AccountStatus                         { return AccountStatus{} }
func (fakeLaunch) AccountLabel(acct string) string                           { return acct }
func (fakeLaunch) WakeWait(db.Q, string, *db.AgentState) *WakeWait           { return nil }
func (fakeLaunch) WorkspaceWait(db.Q, string) *WakeWait                      { return nil }
func (fakeLaunch) CanTake(string, string, Asker) Verdict                     { return Verdict{OK: true} }
func (fakeLaunch) CanChoose(string, string) Verdict                          { return Verdict{OK: true} }
func (fakeLaunch) ModelRefusal(string) string                                { return "" }
func (fakeLaunch) CanChooseModel(string, string, string, *RunsAs) Verdict    { return Verdict{OK: true} }
func (fakeLaunch) ChooseAccount(db.Q, string) bool                           { return true }
func (fakeLaunch) Place(string, map[string]string, Asker) (string, string) {
	return "", "no account can take one more agent"
}
func (fakeLaunch) WorthRepick(string, string, string) bool { return true }
func (fakeLaunch) Standing(string, string) usage.Standing {
	return usage.Standing{RunwayS: math.Inf(1)}
}
func (fakeLaunch) HeldByVendor(string) bool { return false }
func (fakeLaunch) Placing() func()          { return func() {} }
func (fakeLaunch) AccountFor(_ db.Q, _ string, resuming bool) string {
	if resuming {
		return "resume-acct"
	}
	return "room-acct"
}
func (fakeLaunch) CommandFor(agent, _, why, _ string) (string, error) {
	return "hl launch " + agent + " --why '" + why + "'", nil
}

type fakeSpawn struct {
	Spawner
	startedIn, spawned []string
	cmds               []string // the command each start ran, or the why a spawn was given
	trusted            []string
	ok                 bool
	err                error
	said               string                    // what StartIn and SpawnWith say, instead of their own words
	refuse             func(agent string) string // why StartIn starts nothing for agent now (its machine's hold), "" to go on
	readsPrompt        bool                      // a refused start's session read its prompt file before it died
	onStart            func(string)              // observes the record available to the launch
	// gone are worktrees no longer there
	gone map[string]bool
}

func (f *fakeSpawn) WorktreePath(w string) string {
	if f.gone[w] {
		return ""
	}
	return w
}
func (f *fakeSpawn) Trust(agent, wt string) { f.trusted = append(f.trusted, agent+"@"+wt) }
func (f *fakeSpawn) StartIn(agent, wt, cmd string) (bool, string, error) {
	if f.onStart != nil {
		f.onStart(agent)
	}
	f.startedIn = append(f.startedIn, agent+"@"+wt)
	f.cmds = append(f.cmds, cmd)
	if f.refuse != nil {
		if why := f.refuse(agent); why != "" {
			if _, rest, ok := strings.Cut(cmd, "--prompt-file "); ok && f.readsPrompt {
				_ = os.Remove(strings.Trim(strings.Fields(rest)[0], "'"))
			}
			return false, why, nil
		}
	}
	if f.said != "" {
		return f.ok, f.said, f.err
	}
	return f.ok, "start-in said", f.err
}
func (f *fakeSpawn) SpawnWith(agent, repo string, o SpawnOpts) (bool, string, error) {
	f.spawned = append(f.spawned, agent+"@"+repo)
	f.cmds = append(f.cmds, "why "+o.Why)
	if f.said != "" {
		return f.ok, f.said, f.err
	}
	return f.ok, "spawn said\nmore", f.err
}

type fakeAgents struct {
	AgentsPort
	repo string
}

func (a fakeAgents) RepoOf(string) string             { return a.repo }
func (fakeAgents) ReadConfig(string) error            { return nil }
func (fakeAgents) MeasureBegin(db.Q, string, string)  {}
func (fakeAgents) CurrentAccount(db.Q, string) string { return "acct" }

type fakeStatus struct{}

func (fakeStatus) ReadForAgent(string, string) SessionStatus {
	return SessionStatus{SessionID: "sess-1", CtxPct: 12}
}

type fakeObserve struct{ sessions map[string]int }

func (f fakeObserve) LiveSessions() (map[string]int, bool) { return f.sessions, true }

type fakeTyping struct{}

func (fakeTyping) TakeTerminal(string) (func(), bool) { return func() {}, true }

func newManager(t *testing.T) (*Manager, *fakeDelivery, *fakeTerm) {
	t.Helper()
	home := t.TempDir()
	d := &fakeDelivery{idle: 1}
	tm := &fakeTerm{}
	m := &Manager{
		Q: openDB(t), Home: home, Log: func(string, ...any) {}, Roster: team.NewRoster(home),
		Delivery: d, Handoff: fakeHandoff{}, Term: tm, Launch: fakeLaunch{}, Spawn: &fakeSpawn{}, Agents: fakeAgents{},
		Status: fakeStatus{}, Observe: fakeObserve{sessions: map[string]int{}}, Typing: fakeTyping{},
		Now: func() int64 { return int64(time.Now().Unix()) }, Sleep: func(time.Duration) {},
	}
	d.q = m.Q
	return m, d, tm
}

// sessionUp gives the agent an idle session, which ends with its terminal.
func sessionUp(m *Manager, tm *fakeTerm) *fakeTermRun {
	run := &fakeTermRun{pid: 4242, status: "idle"}
	m.TermRun, m.Term = run, &paneTerm{fakeTerm: tm, run: run}
	return run
}

func TestShouldCloseNeedsIdleLongEnoughAndASessionToResume(t *testing.T) {
	m, d, _ := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	row, _ := db.GetAgentState(m.Q, "a")
	now := m.now()
	d.idle = now - 10
	if yes, err := m.ShouldClose("a", states.Idle, row, now, "sess"); err != nil || yes {
		t.Fatalf("recent activity closed it: %v %v", yes, err)
	}
	d.idle = now - states.IdleCloseS - 1
	if yes, _ := m.ShouldClose("a", states.Idle, row, now, ""); yes {
		t.Fatal("closed with no session to resume")
	}
	m.TermRun = &fakeTermRun{status: "busy"}
	if yes, _ := m.ShouldClose("a", states.Idle, row, now, "sess"); yes {
		t.Fatal("closed a working agent")
	}
	m.TermRun = nil
	if yes, err := m.ShouldClose("a", states.Idle, row, now, "sess"); err != nil || !yes {
		t.Fatalf("idle past its window was kept: %v %v", yes, err)
	}
}

func TestClosingRecordsTheResumeAndClosesThePane(t *testing.T) {
	m, _, tm := newManager(t)
	sessionUp(m, tm)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	ok, said, err := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{})
	if err != nil || !ok || !strings.Contains(said, "terminal closed") {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if !row.Closed() || row.ResumeSession.String != "sess-1" || row.Terminal.String != "" || row.Worktree.String != "/wt" || !tm.closedPane {
		t.Fatalf("%+v", row)
	}
	if h, _ := db.GetHandoff(m.Q, "a"); h != "record" {
		t.Fatalf("handoff %q", h)
	}
}

func TestAnIdleCloseArchivesTheRecordItTookAndNotOneAlreadyWaiting(t *testing.T) {
	m, _, tm := newManager(t)
	h := &recordingHandoff{}
	m.Handoff = h
	sessionUp(m, tm)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	if ok, _, _ := m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{}); !ok {
		t.Fatal("not closed")
	}
	sessionUp(m, tm)
	_ = sessionstate.Terminal(m.Q, "b", "t2", "/wt")
	db.SetHandoff(m.Q, "b", "the park's record")
	if ok, _, _ := m.CloseAgent("b", SessionStatus{SessionID: "sess-2"}, CloseOpts{}); !ok {
		t.Fatal("not closed")
	}
	if strings.Join(h.calls, ",") != "archive a: record" {
		t.Fatalf("%q", h.calls)
	}
}

func TestACloseWithNoSessionIdIsRefusedUnlessItDiscardsOnPurpose(t *testing.T) {
	m, _, tm := newManager(t)
	sessionUp(m, tm)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	if ok, said, _ := m.CloseAgent("a", SessionStatus{}, CloseOpts{}); ok || !strings.Contains(said, "no session id") {
		t.Fatalf("%v %q", ok, said)
	}
	if ok, _, _ := m.CloseAgent("a", SessionStatus{}, CloseOpts{Discard: true}); !ok {
		t.Fatal("a fresh start was refused")
	}
}

func TestAClosedAgentIsWokenByResumingItsSessionAndTheStreakWaitsForItsTurn(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg = "Here is your request."
	d.tookPrompt = true
	tm.launchOK = true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop") // a warm cache: it did something just now
	countFailures(t, m.Q, 2)
	// the sweep's view: no process in the table, nothing drawn
	ok, said, err := m.WakeAgent("a", WakeOpts{Force: true})
	if err != nil || !ok || said != "relaunched with the wake prompt" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || !strings.HasSuffix(tm.relaunched[0], "-- --resume sess-1") {
		t.Fatalf("%v", tm.relaunched)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if row.Closed() || row.StopTries != 2 {
		t.Fatalf("%+v", row)
	}
	if _, ok, _ := db.LastEventID(m.Q, "a", "wake"); !ok {
		t.Fatal("no wake event")
	}
	if d.prompt == "" {
		t.Fatal("the wake prompt was not read by the launch")
	}
}

// A task the agent holds has landed in the session that closed: nothing is left to type, and the resume is what brings the agent back to
// it, not a silent give-up each tick (handline.pc-chat, T6740).
func TestAWakeForAHeadAlreadyToldToTheClosedSessionStillResumesIt(t *testing.T) {
	m, d, tm := newManager(t)
	d.head = &db.Request{ID: 47823, Requester: "human"}
	d.tookPrompt = true
	tm.launchOK = true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	ok, said, err := m.WakeAgent("a", WakeOpts{})
	if err != nil || !ok || len(tm.relaunched) != 1 || !strings.HasSuffix(tm.relaunched[0], "-- --resume sess-1") {
		t.Fatalf("%v %q %v %v", ok, said, err, tm.relaunched)
	}
}

// A wake that gives up after its account was reserved says why, once, and has moved nobody.
func TestAWakeThatGivesUpAfterReservingRecordsWhyOnce(t *testing.T) {
	m, d, tm := newManager(t)
	d.head, d.headOnce = &db.Request{ID: 1, Requester: "human"}, true
	tm.launchOK = true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	if ok, said, _ := m.WakeAgent("a", WakeOpts{}); ok || !strings.Contains(said, "nothing to resume it for") || len(tm.relaunched) != 0 {
		t.Fatalf("%v %q %v", ok, said, tm.relaunched)
	}
	count := func(kind string) (n int) {
		m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a' AND kind = ?", kind).Scan(&n)
		return n
	}
	if count("wake_dropped") != 1 || count("moved_account") != 0 {
		t.Fatalf("dropped %d, moved %d", count("wake_dropped"), count("moved_account"))
	}
}

func TestThreeWakesThatStartNothingStallTheAgent(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg = "work"
	tm.launchOK = false
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	for i := 0; i < verdict.MaxTries; i++ {
		if ok, _, err := m.WakeAgent("a", WakeOpts{Force: true}); ok || err != nil {
			t.Fatalf("round %d: %v %v", i, ok, err)
		}
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if row.State != states.Stalled || !row.Closed() || row.ResumeSession.String != "sess-1" {
		t.Fatalf("%+v", row)
	}
}

func TestAWakeWithNothingWaitingIsNotSpent(t *testing.T) {
	m, _, _ := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if ok, said, _ := m.WakeAgent("a", WakeOpts{}); ok || said != NothingWaiting {
		t.Fatalf("%v %q", ok, said)
	}
}

func TestWakePromptByCase(t *testing.T) {
	m, _, _ := newManager(t)
	got, _ := m.WakePrompt("a", true, WakePromptIn{RestartNote: "Restarted.", Waiting: "msg"})
	if got != "Restarted.\n\nmsg" {
		t.Fatalf("%q", got)
	}
	got, _ = m.WakePrompt("a", true, WakePromptIn{WallCut: true})
	if !strings.HasPrefix(got, "The limit has reset;") {
		t.Fatalf("%q", got)
	}
	got, _ = m.WakePrompt("a", false, WakePromptIn{MovedTo: "beta"})
	if !strings.Contains(got, "started on beta") || strings.Contains(got, "Your request") {
		t.Fatalf("%q", got)
	}
	got, _ = m.WakePrompt("a", false, WakePromptIn{WasClosed: true})
	if !strings.Contains(got, "There is no handoff") || !strings.Contains(got, "recorded at /t/s0.jsonl") {
		t.Fatalf("%q", got)
	}
	got, _ = m.WakePrompt("a", false, WakePromptIn{WasClosed: true, Cold: true, Waiting: "msg"})
	if !strings.HasPrefix(got, "Your session was closed while idle") || !strings.HasSuffix(got, "take it first:\n\nmsg") {
		t.Fatalf("a fresh start is handed what woke it, last: %q", got)
	}
	got, _ = m.WakePrompt("a", true, WakePromptIn{MovedTo: "beta", Waiting: "msg"})
	if got != "msg" {
		t.Fatalf("a session resumed on the account it moved to is told what woke it, as any resume: %q", got)
	}
	db.SetHandoff(m.Q, "a", "the record")
	got, _ = m.WakePrompt("a", false, WakePromptIn{WasClosed: true, ContextFull: true})
	if !strings.HasPrefix(got, "Your context was full, so this is a fresh session.") || strings.Contains(got, "could not be resumed") {
		t.Fatalf("a context-full start says why it is fresh: %q", got)
	}
	got, _ = m.WakePrompt("a", freshStart, WakePromptIn{WasClosed: true, CompactAsked: true})
	if !strings.HasPrefix(got, "A compaction was asked for, so this is a fresh session.") || strings.Contains(got, "context was full") {
		t.Fatalf("an asked compaction is not called a full context: %q", got)
	}
}

// A fresh session with no record is pointed at its transcript, each open task it acts on and its inbox.
func TestAFreshStartWithNoRecordIsToldItsTasksAndInbox(t *testing.T) {
	m, _, _ := newManager(t)
	t1, err := db.NewTask(m.Q, "first", "a", "lead", 0, 2, "", 3600, "")
	if err != nil {
		t.Fatal(err)
	}
	t2, _ := db.NewTask(m.Q, "second", "a", "lead", 0, 2, "", 3600, "")
	for _, in := range []WakePromptIn{{WasClosed: true}, {Cold: true}, {}} {
		got, _ := m.WakePrompt("a", false, in)
		want := fmt.Sprintf("Run `hl task show T%d`, `hl task show T%d`, `hl inbox` to see where you were", t1, t2)
		if !strings.Contains(got, want) || !strings.Contains(got, "recorded at /t/s0.jsonl") {
			t.Errorf("%+v: %q", in, got)
		}
	}
}

func TestARestartOwedIsFinishedByTheNextWakeAndBacksOff(t *testing.T) {
	m, _, _ := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	m.oweRestart("a", &owedRestart{By: "p1"})
	row, _ := db.GetAgentState(m.Q, "a")
	if owed, _ := m.owed("a", row); owed == nil {
		t.Fatal("not owed")
	}
	if c, _ := m.ClosedWakeCause("a", row); c == nil || c.Kind != "restart" {
		t.Fatalf("%+v", c)
	}
	db.AddEvent(m.Q, "a", "wake_failed", db.KV{K: "why", V: "boom"})
	countFailures(t, m.Q, 1)
	row, _ = db.GetAgentState(m.Q, "a")
	if w, _ := m.RestartRetryWait("a", row, m.now()); w <= 0 || w > int64(verdict.StuckWake.RetryAfter(1).Seconds()) {
		t.Fatalf("wait %d", w)
	}
	if note, _ := m.RestartRetryNote("a", row); note != "Retrying (1/3): no session" {
		t.Fatalf("%q", note)
	}
	end := must(sessionstate.CurrentEnd(m.Q, "a"))
	if stopped, err := sessionstate.CompleteEndStart(m.Q, "a", end, m.now(), nil, ""); err != nil || stopped {
		t.Fatalf("finish start: %v %v", stopped, err)
	}
	if owed, _ := m.owed("a", row); owed != nil {
		t.Fatal("still owed after a wake")
	}
}

// The wake prompt is a file no rpc renders: the names in it are written out for the agent reading it.
func TestTheWakePromptWritesNamesOutForItsAgent(t *testing.T) {
	m, _, _ := newManager(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'lead', 'p1', 0), (2, 1, 'designer', 'p1', 0)",
	} {
		if _, err := m.Q.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	p, err := m.writeReservedWakePrompt(db.WakeLaunch{Agent: "a2", ID: "x"}, "T9 handed to you by <@a1>")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "T9 handed to you by @lead" {
		t.Fatalf("%q", b)
	}
}

func (d *fakeDelivery) BranchWait(db.Q, string) string { return d.branchWait }
