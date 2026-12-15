package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
)

func TestCloseFreshEndsTheSessionAndForgetsTheOneItWouldResume(t *testing.T) {
	m, _, _ := newManager(t)
	if ok, said, _ := m.CloseFresh("ghost", SessionStatus{}, CloseOpts{}); ok || !strings.Contains(said, "has never been started") {
		t.Fatalf("%v %q", ok, said)
	}
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	ok, said, err := m.CloseFresh("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{KeepPane: true})
	if err != nil || !ok || !strings.Contains(said, "its next wake starts a new session") {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if !isClosed(row) || row.ResumeSession.String != "" {
		t.Fatalf("%+v", row)
	}
	if _, ok, _ := db.LastEventID(m.Q, "a", "fresh_close"); !ok {
		t.Fatal("no fresh_close event")
	}
	// Already closed: the mark stays, only the id goes, and the record is taken for the new start.
	db.SetAgentState(m.Q, "b", states.Idle, 0, "")
	db.SetClosed(m.Q, "b", "sess-2")
	if ok, _, err := m.CloseFresh("b", SessionStatus{}, CloseOpts{}); err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if row, _ := db.GetAgentState(m.Q, "b"); !isClosed(row) || row.ResumeSession.String != "" {
		t.Fatalf("%+v", row)
	}
}

func TestEndSessionClosesWhatIsThereAndRefusesWhatIsNot(t *testing.T) {
	m, d, _ := newManager(t)
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	d.sessionUp = false
	if ok, why, err := m.end("a", "sess-1", SessionStatus{}, CloseOpts{KeepPane: true}); err != nil || ok || !strings.Contains(why, "no session process") {
		t.Fatalf("%v %q %v", ok, why, err)
	}
	d.sessionUp = true
	if ok, why, err := m.end("a", "sess-1", SessionStatus{SessionID: "sess-1"}, CloseOpts{KeepPane: true}); err != nil || !ok || why != "a: session closed, terminal kept" {
		t.Fatalf("%v %q %v", ok, why, err)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); !isClosed(row) || row.ResumeSession.String != "sess-1" {
		t.Fatalf("%+v", row)
	}
	if ok, why, _ := m.end("none", "", SessionStatus{}, CloseOpts{KeepPane: true}); ok || why != "no terminal to close" {
		t.Fatalf("%v %q", ok, why)
	}
}

func TestACacheIsExpiredWhenNothingHasHappenedForTheWarmWindow(t *testing.T) {
	m, _, _ := newManager(t)
	now := m.now()
	if yes, _ := m.cacheExpired("", now); yes {
		t.Fatal("no session: nothing to expire")
	}
	if yes, _ := m.cacheExpired("s", now); !yes {
		t.Fatal("no clock at all counts as cold")
	}
	db.AddEventAt(m.Q, now-10, "a", "Stop")
	if yes, _ := m.cacheExpired("s", now); yes {
		t.Fatal("it answered ten seconds ago")
	}
	if yes, _ := m.cacheExpired("s", now+states.ResumeWarmS+10); !yes {
		t.Fatal("warm past the window")
	}
}

func TestWhatIsOwedAClosedAgentWakesIt(t *testing.T) {
	m, _, _ := newManager(t)
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	db.SetClosed(m.Q, "a", "sess-1")
	db.SetAgentState(m.Q, "a", states.Idle, 0, "")
	row, _ := db.GetAgentState(m.Q, "a")
	if kind, _, err := m.StartOrWakeNeeded("a", row); err != nil || kind != "" {
		t.Fatalf("nothing owed: %q %v", kind, err)
	}
	if w, _ := m.WaitingFor("a"); w {
		t.Fatal("waiting for nothing")
	}
	if wake, _ := m.WouldWake(row); wake {
		t.Fatal("nothing tries to wake it")
	}
	rid := sayTo(t, m.Q, "a", "hello")
	kind, what, err := m.StartOrWakeNeeded("a", row)
	if err != nil || kind != "wake" || !strings.Contains(what, "1 waiting request") {
		t.Fatalf("%q %q %v", kind, what, err)
	}
	if w, _ := m.WaitingFor("a"); !w {
		t.Fatal("a say is waited on")
	}
	if wake, _ := m.WouldWake(row); !wake {
		t.Fatal("a cause wakes it")
	}
	// A due deadline wakes a parked one with no cause; an open session never wakes.
	if _, err := db.CloseIfQueued(m.Q, rid, "withdrawn", ""); err != nil {
		t.Fatal(err)
	}
	row.State, row.WakeAt.Valid, row.WakeAt.Int64 = states.Parked, true, 1
	if wake, _ := m.WouldWake(row); !wake {
		t.Fatal("due while parked")
	}
	open, _ := db.GetAgentState(m.Q, "b")
	if wake, _ := m.WouldWake(open); wake {
		t.Fatal("no row")
	}
	// No terminal and work queued: started, not woken.
	if kind, what, _ := m.StartOrWakeNeeded("c", nil); kind != "" || what != "" {
		t.Fatal("a stranger with nothing waiting")
	}
	sayTo(t, m.Q, "c", "hi")
	if kind, what, _ := m.StartOrWakeNeeded("c", nil); kind != "start" || what != "work waiting" {
		t.Fatalf("%q %q", kind, what)
	}
}

func TestRestartAgentRefusesAWorkingAgentAndRestartsAnIdleOneInPlace(t *testing.T) {
	m, d, tm := newManager(t)
	tm.launchOK = true
	d.waitingMsg, d.tookPrompt = "Restarted.", true
	if ok, said, _ := m.RestartAgent("ghost", SessionStatus{}, RestartOpts{}); ok || said != "it has never been started" {
		t.Fatalf("%v %q", ok, said)
	}
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	run := &fakeTermRun{pid: 4242, status: "busy"}
	m.TermRun = run
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{}); ok || !strings.Contains(said, "mid-turn") {
		t.Fatalf("%v %q", ok, said)
	}
	run.bgIdle = true // past its turn, its subagents running on
	db.SetAgentState(m.Q, "a", states.Handoff, 0, "")
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{Force: true}); ok || said != "it is mid-handoff" {
		t.Fatalf("%v %q", ok, said)
	}
	db.SetAgentState(m.Q, "a", states.Idle, 0, "")
	db.AddEvent(m.Q, "a", "Stop")
	tm.bgWork = "2 background tasks"
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true}); ok || !strings.Contains(said, "background work") {
		t.Fatalf("a shell in the background was stopped: %v %q", ok, said)
	}
	d.subagents = "a waits for its 2 subagents"
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{}); ok {
		t.Fatalf("the daemon's own restart stopped its subagents: %q", said)
	}
	ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{By: "boss", Person: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(tm.relaunched) != 1 || !strings.HasSuffix(tm.relaunched[0], "--resume sess-1") || tm.closedPane {
		t.Fatalf("relaunched %v, pane closed %v", tm.relaunched, tm.closedPane)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); isClosed(row) {
		t.Fatalf("%+v", row)
	}
}

func TestCompactWritesTheAskForAnOpenAgentMidTurnAndRestartsAClosedOneFresh(t *testing.T) {
	m, d, tm := newManager(t)
	tm.launchOK = true
	d.waitingMsg, d.tookPrompt = "Restarted.", true
	stop := func() error { t.Fatal("stopped a turn with compact_now_stops_turn off"); return nil }
	if ok, said, _ := m.Compact("ghost", SessionStatus{}, "", stop); ok || said != "it has never been started" {
		t.Fatalf("%v %q", ok, said)
	}
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	db.SetAgentState(m.Q, "a", states.Handoff, 0, "")
	if ok, said, _ := m.Compact("a", SessionStatus{SessionID: "sess-1"}, "boss", stop); ok || said != "it is mid-handoff" {
		t.Fatalf("%v %q", ok, said)
	}
	db.SetAgentState(m.Q, "a", states.Running, 0, "")
	if ok, said, err := m.Compact("a", SessionStatus{SessionID: "sess-1"}, "boss", stop); err != nil || !ok || !strings.Contains(said, "once its turn ends") {
		t.Fatalf("mid-turn is waited for, not refused: %v %q %v", ok, said, err)
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "a", states.CompactAskedKind); !ok || p["by"] != "boss" {
		t.Fatalf("ask %v %v", ok, p)
	}
	if len(tm.relaunched) != 0 {
		t.Fatalf("an open session is not restarted by the call: %v", tm.relaunched)
	}
	db.SetTerminal(m.Q, "c", "t2", "/wt")
	db.SetClosed(m.Q, "c", "sess-9")
	if ok, said, err := m.Compact("c", SessionStatus{}, "", stop); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if _, _, asked, _ := db.LastEvent(m.Q, "c", states.CompactAskedKind); asked {
		t.Fatal("a closed agent has no turn to wait for")
	}
	if _, p, ok, _ := db.LastEvent(m.Q, "c", RestartOwedKind); !ok || p["fresh"] != true || p["by"] != actor.OwnerKey {
		t.Fatalf("restarted fresh: %v %v", ok, p)
	}
}

func TestAWakeNobodyGaveACauseSaysWhatEndedTheLastSession(t *testing.T) {
	m, _, _ := newManager(t)
	cause := func(agent string, events ...db.KV) string {
		t.Helper()
		db.SetTerminal(m.Q, agent, "", "/wt")
		db.SetClosed(m.Q, agent, "")
		for _, e := range events {
			if _, err := db.AddEvent(m.Q, agent, e.K, db.KV{K: "kind", V: e.V}); err != nil {
				t.Fatal(err)
			}
		}
		row, _ := db.GetAgentState(m.Q, agent)
		return m.wakeCause(agent, row, "")
	}
	for _, c := range []struct {
		agent, want string
		events      []db.KV
	}{
		{"plain", "wake", nil},
		{"fresh", "fresh close", []db.KV{{K: "fresh_close"}}},
		{"full", "context_full", []db.KV{{K: "park", V: "context"}}},
		{"walled", "wake", []db.KV{{K: "park", V: "usage"}}},
		{"idle", "idle_close", []db.KV{{K: IdleCloseKind}}},
	} {
		if got := cause(c.agent, c.events...); got != c.want {
			t.Errorf("%s: %q, want %q", c.agent, got, c.want)
		}
	}
	row, _ := db.GetAgentState(m.Q, "idle")
	if got := m.wakeCause("idle", row, "acct2"); got != "move" {
		t.Errorf("a move says so: %q", got)
	}
	row.ClosedAt.Int64 += 10 // the idle close was of an earlier session
	if got := m.wakeCause("idle", row, ""); got != "wake" {
		t.Errorf("an event before the close says nothing of it: %q", got)
	}
}

func TestATaskTheHolderRuleHoldsWakesNobody(t *testing.T) {
	m, _, _ := newManager(t)
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	db.SetClosed(m.Q, "a", "sess-1")
	db.SetAgentState(m.Q, "a", states.Idle, 0, "")
	held, _ := db.NewTask(m.Q, "held", "a", "boss", 0, 2, "", 0, "")
	other, _ := db.NewTask(m.Q, "other", "a", "boss", 0, 2, "", 0, "")
	if err := db.SetCurrentTask(m.Q, "a", held, true); err != nil {
		t.Fatal(err)
	}
	// other's delivery is queued, but a holds held: the holder rule keeps it back, so it is no work to wake a for
	rid, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Body: "other", Kind: "task"})
	db.LinkRequest(m.Q, other, rid)
	row, _ := db.GetAgentState(m.Q, "a")
	if c, err := m.ClosedWakeCause("a", row); err != nil || c != nil {
		t.Fatalf("woken for a held task: %+v %v", c, err)
	}
	// once a holds no open task, the same request is work
	db.SetCurrentTask(m.Q, "a", 0, false)
	if c, _ := m.ClosedWakeCause("a", row); c == nil || c.Kind != "work" {
		t.Fatalf("not woken for work it can take: %+v", c)
	}
}

func TestAHolderWithItsTaskLandedIsWokenForTheTasksBehindIt(t *testing.T) {
	m, _, _ := newManager(t)
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	db.SetClosed(m.Q, "a", "sess-1")
	db.SetAgentState(m.Q, "a", states.Idle, 0, "")
	held, _ := db.NewTask(m.Q, "held", "a", "boss", 0, 2, "", 0, "")
	other, _ := db.NewTask(m.Q, "other", "a", "boss", 0, 2, "", 0, "")
	// held was delivered and landed and is unfinished; other's delivery is queued behind it
	hr, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Body: "held", Kind: "task"})
	db.LinkRequest(m.Q, held, hr)
	db.MarkDelivered(m.Q, hr)
	if err := db.MarkLanded(m.Q, hr); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(m.Q, "a", held, true); err != nil {
		t.Fatal(err)
	}
	rid, _ := db.AddRequest(m.Q, db.NewRequest{Requester: "boss", Target: "a", Body: "other", Kind: "task"})
	db.LinkRequest(m.Q, other, rid)
	row, _ := db.GetAgentState(m.Q, "a")
	if c, err := m.ClosedWakeCause("a", row); err != nil || c == nil || c.Kind != "work" {
		t.Fatalf("a closed holder with its task landed and work behind it is not woken: %+v %v", c, err)
	}
}

func TestRestartHungEndsABusyTurnWithoutWaitingAndWakesItInANewTerminal(t *testing.T) {
	m, d, tm := newManager(t)
	tm.launchOK = true
	d.waitingMsg, d.tookPrompt = "Restarted.", true
	db.SetTerminal(m.Q, "a", "t1", "/wt")
	db.SetAgentState(m.Q, "a", states.Running, 0, "")
	tm.busy = true // its screen stays mid-turn
	m.TermRun = &fakeTermRun{pid: 4242, status: "busy"}
	if ok, said, _ := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{Force: true}); ok {
		t.Fatalf("a forced restart waits for the busy turn and gives up: %q", said)
	}
	sp := m.Spawn.(*fakeSpawn)
	sp.ok = true
	ok, said, err := m.RestartHung("a", SessionStatus{SessionID: "sess-1"}, false, "the daemon", "heal")
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if !tm.closedPane || len(sp.startedIn) != 1 || sp.startedIn[0] != "a@/wt" {
		t.Fatalf("pane closed %v, started in %v", tm.closedPane, sp.startedIn)
	}
	if _, owed, ok, _ := db.LastEvent(m.Q, "a", RestartOwedKind); !ok || owed["fresh"] != false || owed["by"] != "the daemon" {
		t.Fatalf("the restart is recorded as resuming its conversation: %v", owed)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.State == states.Running {
		t.Fatalf("still RUNNING: %+v", row)
	}
}

func TestLetGoClosesAClosedAgentsTerminalButLeavesAnOpenSessionAndForgetConversationDropsTheResume(t *testing.T) {
	m, _, tm := newManager(t)
	if err := db.SetTerminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.LetGo("a"); err != nil || ok || !strings.Contains(said, "still open") || tm.closedPane {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if err := db.SetClosed(m.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := m.LetGo("a"); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if !tm.closedPane || row.Terminal.String != "" || row.ResumeSession.String != "sess-1" || row.Worktree.String != "/wt" {
		t.Fatalf("%+v", row)
	}
	if err := m.ForgetConversation("a"); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.ResumeSession.String != "" {
		t.Fatalf("%+v", row)
	}
	if ok, _, err := m.LetGo("never"); err != nil || !ok {
		t.Fatal("an agent never started is let go at once")
	}
}

// clockHandoff gives each named session's transcript a cache clock: its last response and an hour's TTL; any other session has none.
type clockHandoff struct {
	fakeHandoff
	at map[string]int64
}

func (h clockHandoff) CacheClock(_ db.Q, _, session string) (int64, int64, bool, bool) {
	at, ok := h.at[session]
	return at, 3600, ok, ok
}

func (clockHandoff) CacheMargin(int64) int64 { return 300 }

func TestCacheUntilIsWhenTheWakeStopsResuming(t *testing.T) {
	const keepPane, paneMayClose = true, true
	m, _, _ := newManager(t)
	now := m.now()
	m.Handoff = clockHandoff{at: map[string]int64{"sess-1": now - 20*60, "": now - 30*60}}
	check(db.SetTerminal(m.Q, "a", "t1", "/wt"))
	if ok, why, err := m.end("a", "sess-1", SessionStatus{SessionID: "sess-1"}, CloseOpts{KeepPane: keepPane}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, why, err)
	}
	if until, ok, err := m.CacheUntil("a"); err != nil || !ok || until != now+40*60-300 {
		t.Fatalf("closed 20 min after an hour-cached turn: %d (now %d) %v %v", until, now, ok, err)
	}
	if m.cachePast("a", "sess-1", now+40*60-301) || !m.cachePast("a", "sess-1", now+40*60-300) {
		t.Fatal("the wake and the view read one clock")
	}
	check(db.ForgetResume(m.Q, "a"))
	if _, ok, err := m.CacheUntil("a"); err != nil || ok {
		t.Fatalf("closed with nothing to resume: no cache to show, %v %v", ok, err)
	}

	check(db.SetTerminal(m.Q, "b", "t2", "/wt2"))
	if until, ok, err := m.CacheUntil("b"); err != nil || !ok || until != now+30*60-300 {
		t.Fatalf("live, idle 30 min after an hour-cached turn: %d (now %d) %v %v", until, now, ok, err)
	}

	check(db.SetTerminal(m.Q, "c", "t3", "/wt3"))
	if _, err := m.Q.Exec("UPDATE agent_state SET resume_session = 'no-transcript' WHERE agent = 'c'"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := m.CacheUntil("c"); err != nil || ok {
		t.Fatalf("no transcript and no activity: nothing to go by, %v %v", ok, err)
	}
	must(db.AddEventAt(m.Q, now-100, "c", "Stop"))
	if until, ok, err := m.CacheUntil("c"); err != nil || !ok || until != now-100+states.ResumeWarmS {
		t.Fatalf("no transcript: last activity and the warm window, %d %v %v", until, ok, err)
	}
}
