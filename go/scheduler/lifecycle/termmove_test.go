package lifecycle

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
)

// fakeTermRun is the session file of one terminal agent: its pid and what it reports. The session dies with the pane unless survives.
type fakeTermRun struct {
	pid      int
	status   string
	survives bool
	told     []string
	outside  bool  // the session runs in another pane than the one handed in
	started  int64 // the start time of the process now at pid; 0 reads as unknown
	bgIdle   bool  // the screen shows the prompt idle with background work running
}

func (f *fakeTermRun) Session(string) (int, string)       { return f.pid, f.status }
func (f *fakeTermRun) PidGone(int) bool                   { return f.status == "" }
func (f *fakeTermRun) PidStart(int) int64                 { return f.started }
func (f *fakeTermRun) PaneHolds(string, int) (bool, bool) { return !f.outside, true }
func (f *fakeTermRun) State(string) verdict.State {
	in := verdict.Input{Status: f.status}
	if f.bgIdle {
		in.Screen = verdict.ScreenBackground
	}
	return verdict.AgentState(in)
}
func (f *fakeTermRun) Tell(a, op, text string) error {
	f.told = append(f.told, a+"|"+op+"|"+text)
	return nil
}

// paneTerm closes a pane and, unless the session survives it, ends the session in it.
type paneTerm struct {
	*fakeTerm
	run     *fakeTermRun
	refuse  bool
	handles []string
}

func (p *paneTerm) TerminalPresence(handle string) (bool, bool) {
	if p.refuse {
		return true, true
	}
	return !slices.Contains(p.handles, handle), true
}

func (p *paneTerm) CloseTerminal(h string) (bool, string) {
	p.handles = append(p.handles, h)
	if p.refuse {
		return false, "the host kept it"
	}
	if !p.run.survives {
		p.run.status = ""
	}
	return p.fakeTerm.CloseTerminal(h)
}

type termMoveRig struct {
	*moveRig
	run  *fakeTermRun
	pane *paneTerm
	sp   *fakeSpawn
	d    *fakeDelivery
}

func newTermMoveRig(t *testing.T) *termMoveRig {
	t.Helper()
	m, d, tm := newManager(t)
	d.waitingMsg, d.tookPrompt, tm.launchOK = "work", true, true
	run := &fakeTermRun{pid: 4242, status: "idle"}
	pane := &paneTerm{fakeTerm: tm, run: run}
	sp := &fakeSpawn{ok: true}
	l := &moveLaunch{dest: "beta"}
	m.Term, m.TermRun, m.Spawn, m.Launch = pane, run, sp, l
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	if _, err := m.Q.Exec("UPDATE agent_state SET resume_session = 'sess-1' WHERE agent = 'a'"); err != nil {
		t.Fatal(err)
	}
	g := newMoveRigOn(m, l)
	return &termMoveRig{moveRig: g, run: run, pane: pane, sp: sp, d: d}
}

func TestATerminalAgentAtTheWallIsClosedByItsPaneAndStartsFreshOnTheOtherAccount(t *testing.T) {
	for _, kind := range []string{"usage", "usage_7d"} {
		g := newTermMoveRig(t)
		if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: kind, Reason: "wall"}, ""); !ok || err != nil {
			t.Fatalf("%s: %v %v", kind, ok, err)
		}
		if len(g.pane.handles) != 1 || g.pane.handles[0] != "t1" || len(g.sp.startedIn) != 1 || g.sp.startedIn[0] != "a@/wt" {
			t.Fatalf("%s: closed %v started %v", kind, g.pane.handles, g.sp.startedIn)
		}
		if len(g.pane.relaunched) != 0 {
			t.Fatalf("%s: nothing is typed into the old pane: %v", kind, g.pane.relaunched)
		}
		if strings.Contains(g.sp.cmds[0], "--resume") {
			t.Fatalf("%s: another account's cache holds nothing of the conversation, yet it resumed: %q", kind, g.sp.cmds[0])
		}
		if row := g.row(t); row.Account.String != "beta" || row.Closed() {
			t.Fatalf("%s: %+v", kind, row)
		}
		if c, _ := db.Cursor(g.m.Q, wallCutKey("a")); c != 0 {
			t.Fatalf("%s: the wall mark outlived the wake", kind)
		}
	}
}

func TestAMoveToAnotherAccountStartsFreshFromTheHandoff(t *testing.T) {
	for name, c := range map[string]struct {
		kind string
		ctx  int64
	}{
		"early":    {states.EarlyUsageTrigger, 0},
		"login":    {LoginTrigger, 0},
		"context":  {"context", 0},
		"too big":  {"usage", ResumeMaxContext},
		"just fit": {"usage", ResumeMaxContext - 1},
	} {
		g := newTermMoveRig(t)
		g.m.Handoff = fakeHandoff{ctx: c.ctx}
		if _, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: c.kind, Reason: name}, ""); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		resumed := len(g.sp.cmds) > 0 && strings.Contains(g.sp.cmds[0], "--resume")
		if resumed {
			t.Fatalf("%s: resumed %v: %v", name, resumed, g.sp.cmds)
		}
	}
}

func TestAWallWithNowhereToGoKeepsTheConversationForTheResetAndOwesItTheWake(t *testing.T) {
	g := newTermMoveRig(t)
	g.l.dest = ""
	if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	row := g.row(t)
	if !row.Closed() || row.ResumeSession.String != "sess-1" || row.State != states.Parked || len(g.sp.startedIn) != 0 {
		t.Fatalf("%+v %v", row, g.sp.startedIn)
	}
	g.d.waitingMsg = ""
	if g.m.waitingFor("a") {
		t.Fatal("owed its wake before its park is up")
	}
	due := func(t *testing.T) *termMoveRig {
		t.Helper()
		g := newTermMoveRig(t)
		g.l.dest = ""
		g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, "")
		g.d.waitingMsg = ""
		row := g.row(t)
		_ = sessiontest.Park(g.m.Q, "a", states.Parked, 1, row.ParkReason.String, row.Detail.String)
		return g
	}
	if g := due(t); !g.m.waitingFor("a") {
		t.Fatal("the cut turn is not owed its wake at the reset")
	}
	// The mark ends however the close it belongs to ends: a session up again, a fresh close, a later close.
	for name, end := range map[string]func(g *termMoveRig){
		"up":    func(g *termMoveRig) { _ = sessionstate.Up(g.m.Q, "a") },
		"fresh": func(g *termMoveRig) { check(sessionstate.ForgetConversation(g.m.Q, "a")) },
		"later close": func(g *termMoveRig) {
			g.m.Q.Exec("UPDATE agent_state SET closed_at = closed_at + 60 WHERE agent = 'a'")
		},
	} {
		g := due(t)
		end(g)
		if g.m.wallCutDue("a") {
			t.Fatalf("%s: the mark outlived its close", name)
		}
	}
}

func TestATerminalAgentOnAnExpiredLoginIsClosedByItsPaneAndRelaunchedFreshOnTheOtherAccount(t *testing.T) {
	g := newTermMoveRig(t)
	if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: LoginTrigger, Reason: "login expired on alpha"}, ""); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	row := g.row(t)
	if len(g.pane.handles) != 1 || len(g.sp.startedIn) != 1 || row.Account.String != "beta" || row.Closed() {
		t.Fatalf("closed %v started %v %+v", g.pane.handles, g.sp.startedIn, row)
	}
}

// A turn the account refused for want of usage credits failed at once: no note is asked, and the conversation, with the message that
// turn never answered, starts fresh on the other account from its handoff and is told so.
func TestAnAgentOnAnAccountThatCannotRunItsModelStartsFreshElsewhereAtOnce(t *testing.T) {
	g := newTermMoveRig(t)
	g.v.E.NoteHold = func(db.Q, string, string, int64) bool { return true }
	if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: CreditsTrigger, Reason: "cannot run m on alpha"}, ""); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if len(g.pane.handles) != 1 || len(g.sp.cmds) != 1 || strings.Contains(g.sp.cmds[0], "--resume") {
		t.Fatalf("closed %v started %v", g.pane.handles, g.sp.cmds)
	}
	if !strings.Contains(g.d.prompt, "this session was started on beta") {
		t.Fatalf("not told it moved: %q", g.d.prompt)
	}
	if row := g.row(t); row.Account.String != "beta" || row.Closed() {
		t.Fatalf("%+v", row)
	}
}

func TestAnAgentOnAnEndedAccountFinishesItsTurnAndNoteBeforeItMoves(t *testing.T) {
	g := newTermMoveRig(t)
	ended := HandoffTrigger{Kind: EndedTrigger, Reason: "subscription ended on alpha"}
	g.run.status = "busy"
	if ok, err := g.v.PerformHandoff("a", ended, "beta"); !ok || err != nil || len(g.pane.handles) != 0 {
		t.Fatalf("an ended account still answers, so a live turn is not cut off: %v %v %v", ok, err, g.pane.handles)
	}
	g.run.status = "idle"
	g.v.E.NoteHold = func(db.Q, string, string, int64) bool { return true }
	if ok, err := g.v.PerformHandoff("a", ended, "beta"); !ok || err != nil || len(g.pane.handles) != 0 {
		t.Fatalf("it writes its note first: %v %v %v", ok, err, g.pane.handles)
	}
	g.v.E.NoteHold = func(db.Q, string, string, int64) bool { return false }
	if ok, err := g.v.PerformHandoff("a", ended, "beta"); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if row := g.row(t); len(g.pane.handles) != 1 || row.Account.String != "beta" {
		t.Fatalf("closed %v %+v", g.pane.handles, row)
	}
}

func TestATerminalAgentAtAFullContextIsClosedByItsPaneAndParkedForAFreshWake(t *testing.T) {
	g := newTermMoveRig(t)
	db.MarkNoteWait(g.m.Q, "a", "context", g.m.now())
	if ok, _ := g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "190k of 200k"}, ""); !ok {
		t.Fatal("degraded")
	}
	if _, _, waits, _ := db.NoteWait(g.m.Q, "a"); waits {
		t.Fatal("the note wait outlived the handoff")
	}
	row := g.row(t)
	if len(g.pane.handles) != 1 || !row.Closed() || row.ResumeSession.String != "" || row.Terminal.String != "" || row.State != states.Parked || row.Worktree.String != "/wt" {
		t.Fatalf("%v %+v", g.pane.handles, row)
	}
	if len(g.sp.startedIn) != 0 {
		t.Fatalf("a context handoff starts nothing itself: %v", g.sp.startedIn)
	}
	if ok, said, _ := g.m.WakeAgent("a", WakeOpts{}); !ok || len(g.sp.startedIn) != 1 || len(g.pane.relaunched) != 0 {
		t.Fatalf("%v %q %v", ok, said, g.sp.startedIn)
	}
}

func TestATerminalThatWillNotCloseIsNotRelaunchedOver(t *testing.T) {
	for name, set := range map[string]func(g *termMoveRig){
		"the host keeps the pane":       func(g *termMoveRig) { g.pane.refuse = true },
		"the session outlives its pane": func(g *termMoveRig) { g.run.survives = true },
	} {
		g := newTermMoveRig(t)
		set(g)
		g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "5h wall"}, "")
		row := g.row(t)
		wantState := states.Parked
		if g.run.survives {
			wantState = states.Handoff
		}
		if row.Closed() || len(g.sp.startedIn) != 0 || row.State != wantState || !g.run.survives && states.ParkReason(row) != verdict.ParkMoving {
			t.Fatalf("%s: %+v started %v", name, row, g.sp.startedIn)
		}
		if g.run.survives && !g.m.stillEnding("a") {
			t.Fatal("the live process was not kept")
		}
		if _, ok, _ := db.LastEventID(g.m.Q, "a", "close_failed"); !ok {
			t.Fatalf("%s: the failure is not on the record", name)
		}
		if g.run.survives && row.Terminal.String != "" {
			t.Fatalf("%s: the pane is closed and the row still names it", name)
		}
	}
}

func TestATerminalSessionWhoseFileCannotBeReadIsNeverClosed(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.pid, g.run.status = 0, "unknown"
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	if len(g.pane.handles) != 0 || g.row(t).Closed() {
		t.Fatalf("closed %v", g.pane.handles)
	}
}

func TestATerminalAgentMidTurnIsNotHandedOffAndAForcedOneIsNotInterrupted(t *testing.T) {
	g := newTermMoveRig(t)
	for _, status := range []string{"busy", "waiting", "unknown"} {
		g.run.status = status
		if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); !ok || err != nil {
			t.Fatalf("%s: %v %v", status, ok, err)
		}
		if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "forced", Reason: "by hand"}, "beta"); ok || err == nil {
			t.Fatalf("forced %s: a person is told it did not happen: %v %v", status, ok, err)
		}
		if len(g.pane.handles) != 0 || g.row(t).Closed() {
			t.Fatalf("%s: closed %v", status, g.pane.handles)
		}
	}
}

func TestATerminalClearThatBackgroundWorkHoldsOffIsToldThroughItsSessionAndSettledWhenTheWorkEnds(t *testing.T) {
	g := newTermMoveRig(t)
	g.bg = "npm test"
	if ok, _ := g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, ""); !ok {
		t.Fatal("degraded")
	}
	if len(g.run.told) != 1 || !strings.Contains(g.run.told[0], "will be cleared in 5m") || len(g.pane.handles) != 0 {
		t.Fatalf("told %v closed %v", g.run.told, g.pane.handles)
	}
	if owed, _ := g.v.SettleOwedClear("a"); !owed || len(g.pane.handles) != 0 || len(g.run.told) != 1 {
		t.Fatalf("owed %v closed %v", owed, g.pane.handles)
	}
	g.bg = ""
	if owed, _ := g.v.SettleOwedClear("a"); !owed || len(g.pane.handles) != 1 {
		t.Fatalf("owed %v closed %v", owed, g.pane.handles)
	}
	if row := g.row(t); row.State != states.Parked || !row.Closed() {
		t.Fatalf("%+v", row)
	}
}

// A context clear and a usage move wait for background work past a turn that has ended: deferred, with nothing told or owed.
func TestAContextClearWaitsForBackgroundWorkPastTheTurn(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		bgIdle     bool
	}{{"idle with background", "context", true}, {"mid-turn", "context", false}, {"a usage move", "usage", true}} {
		g := newTermMoveRig(t)
		g.run.status, g.run.bgIdle, g.bg = "busy", c.bgIdle, "vite"
		if ok, _ := g.v.PerformHandoff("a", HandoffTrigger{Kind: c.kind, Reason: "full"}, ""); !ok {
			t.Fatalf("%s: degraded", c.name)
		}
		if len(g.run.told) != 0 || len(g.pane.handles) != 0 || g.v.clearOwed("a") != 0 {
			t.Fatalf("%s: told %v closed %v", c.name, g.run.told, g.pane.handles)
		}
	}
}

// A clear owed at a usage wall with no room keeps the five minutes the agent was told: background work holds the close until then, not
// after, also with the limit dialog in place of its prompt; a running turn still holds it. The close parks it to wake at the reset, its
// note saying what was cut off.
func TestAnOwedClearAtTheWallComesWhenItsMinutesAreUp(t *testing.T) {
	for _, c := range []struct {
		name           string
		bgIdle, dialog bool
		closes         bool
	}{{"idle with background", true, false, true}, {"the limit dialog up", false, true, true}, {"mid-turn", false, false, false}} {
		g := newTermMoveRig(t)
		now := g.m.now()
		g.m.Now = func() int64 { return now } // the wake is checked against now+1000: a second ticking past the close would miss it
		g.l.dest = ""                         // no account has room
		g.v.E.LimitDialogOpen = func(string) bool { return true }
		g.run.status, g.run.bgIdle, g.d.owesNothing, g.bg = "busy", true, false, "npm test"
		g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, "")
		if g.v.clearOwed("a") == 0 || len(g.pane.handles) != 0 {
			t.Fatalf("%s: not owed (closed %v)", c.name, g.pane.handles)
		}
		if owed, _ := g.v.SettleOwedClear("a"); !owed || len(g.pane.handles) != 0 {
			t.Fatalf("%s: closed before its time: %v", c.name, g.pane.handles)
		}
		g.run.bgIdle = c.bgIdle
		g.v.E.LimitDialogOpen = func(string) bool { return c.dialog }
		if err := db.SetCursor(g.m.Q, "clear_owed:a", g.m.now()-states.BgGraceS); err != nil {
			t.Fatal(err)
		}
		if owed, _ := g.v.SettleOwedClear("a"); !owed || (len(g.pane.handles) == 1) != c.closes {
			t.Fatalf("%s: closed %v", c.name, g.pane.handles)
		}
		if !c.closes {
			continue
		}
		row := g.row(t)
		if row.State != states.Parked || !row.Closed() || !row.WakeAt.Valid || row.WakeAt.Int64 != g.m.now()+1000 {
			t.Fatalf("%s: not parked for the reset: %+v", c.name, row)
		}
		if rec, _ := db.GetHandoff(g.m.Q, "a"); !strings.Contains(rec, "Cut off by the clear") {
			t.Fatalf("%s: the note does not say what was cut off: %q", c.name, rec)
		}
	}
}

func TestATerminalNoticeThatFailsStillLeavesTheClearOwed(t *testing.T) {
	g := newTermMoveRig(t)
	g.bg = "npm test"
	g.m.TermRun = failingTell{g.run}
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	if g.v.clearOwed("a") == 0 {
		t.Fatal("the clear is not owed")
	}
}

type failingTell struct{ *fakeTermRun }

func (failingTell) Tell(string, string, string) error { return errors.New("no socket") }

func TestASessionThatOutlivedItsPaneIsRecordedClosedOnceItsPidIsGoneAndThenRelaunchedFresh(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.survives = true
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	if row := g.row(t); row.Closed() || row.Terminal.String != "" {
		t.Fatalf("%+v", row)
	}
	// still alive: every tick looks, nothing is closed and nothing is started over it
	for i := 0; i < 3; i++ {
		g.v.SettleOwedClear("a")
	}
	if g.row(t).Closed() || len(g.sp.startedIn) != 0 {
		t.Fatal("closed or relaunched over a live session")
	}
	g.run.status = "" // the orphan exits
	g.v.SettleOwedClear("a")
	row := g.row(t)
	if !row.Closed() || row.ResumeSession.String != "" {
		t.Fatalf("%+v", row)
	}
	g.m.Q.Exec("UPDATE agent_state SET wake_at = ? WHERE agent = 'a'", g.m.now()) // the park's backoff has run out
	if ok, said, _ := g.m.WakeAgent("a", WakeOpts{}); !ok || len(g.sp.startedIn) != 1 {
		t.Fatalf("%v %q %v", ok, said, g.sp.startedIn)
	}
}

func TestAReusedPidReadsAsTheSessionHavingEnded(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.survives, g.run.started = true, 100
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	g.v.SettleOwedClear("a")
	if g.row(t).Closed() {
		t.Fatal("closed over a live session")
	}
	g.run.started = 200 // another process has the number now; the status still reads running
	g.v.SettleOwedClear("a")
	if !g.row(t).Closed() {
		t.Fatalf("%+v", g.row(t))
	}
}

func TestRecoveryAfterRunnerTerminalClosedKeepsResumeAndCutOff(t *testing.T) {
	g := newTermMoveRig(t)
	check(db.SetHandoff(g.m.Q, "a", "record"))
	end, _, err := sessionstate.AskEnd(g.m.Q, sessionstate.End{Agent: "a", ID: "end", Step: "ending", StepAt: g.m.now(), Why: "context", AskedBy: "daemon", Next: "nothing", SessionID: "sess-1", Terminal: "t1"}, sessionstate.EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	end, err = sessionstate.KeepEndProcess(g.m.Q, *end, 0, 0, 0, "sess-1", "t1", "sess-1", "\n\n## Cut off by the clear\nwork stopped")
	if err != nil || end == nil {
		t.Fatalf("proof: %+v %v", end, err)
	}
	// The terminal host accepted the close before the daemon recorded it.
	g.pane.handles = append(g.pane.handles, "t1")
	g.run.status = ""
	if err := g.v.ResumeHandoff(*end); err != nil {
		t.Fatal(err)
	}
	row := g.row(t)
	if !row.Closed() || row.ResumeSession.String != "sess-1" || row.Terminal.String != "" || !strings.Contains(row.Handoff.String, "work stopped") {
		t.Fatalf("recovered close: %+v", row)
	}
	if current, err := sessionstate.CurrentEnd(g.m.Q, "a"); err != nil || current != nil {
		t.Fatalf("end remains: %+v %v", current, err)
	}
}

func TestASessionStillThereAfterTheBoundIsReportedOnceAndNeverStartedOver(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.survives = true
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	if _, err := g.m.Q.Exec("UPDATE session_ends SET deadline=? WHERE agent='a'", g.m.now()-1); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		g.v.SettleOwedClear("a")
	}
	var n int
	g.m.Q.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a' AND kind = 'needs_you'").Scan(&n)
	if n != 1 || g.row(t).Closed() || len(g.sp.startedIn) != 0 {
		t.Fatalf("needs_you %d, closed %v, started %v", n, g.row(t).Closed(), g.sp.startedIn)
	}
	g.run.status = "" // a person ended it after all
	g.v.SettleOwedClear("a")
	if !g.row(t).Closed() {
		t.Fatal("not recorded closed once it ended")
	}
}

func TestAnOwedClearWhoseOrphanExitsEndsLikeANormalClear(t *testing.T) {
	g := newTermMoveRig(t)
	g.bg = "npm test"
	g.run.survives = true
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	if err := db.SetCursor(g.m.Q, "clear_owed:a", g.m.now()-states.BgGraceS-1); err != nil {
		t.Fatal(err)
	}
	g.v.SettleOwedClear("a") // times out: the pane closes, the session stays
	if row := g.row(t); row.Closed() || row.State == states.Parked {
		t.Fatalf("%+v", row)
	}
	g.v.SettleOwedClear("a") // still there: nothing is closed twice
	g.run.status = ""
	g.v.SettleOwedClear("a")
	row := g.row(t)
	if !row.Closed() || row.State != states.Parked || row.WakeAt.Int64 == 0 || row.WakeAt.Int64 > g.m.now() {
		t.Fatalf("%+v", row)
	}
	if h, _ := db.GetHandoff(g.m.Q, "a"); !strings.Contains(h, "Cut off by the clear") || !strings.Contains(h, "npm test") {
		t.Fatalf("record %q", h)
	}
	if g.v.clearOwed("a") != 0 {
		t.Fatal("still owed")
	}
}

func TestASecondSessionOutsideTheClosedPaneIsReportedAndDoesNotFailTheClose(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.survives, g.run.outside = true, true
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	row := g.row(t)
	if !row.Closed() || row.Terminal.String != "" {
		t.Fatalf("the pane's own end is proved by the pane: %+v", row)
	}
	if _, ok, _ := db.LastEventID(g.m.Q, "a", "needs_you"); !ok {
		t.Fatal("the stray session is not on the record")
	}
	if _, ok, _ := db.LastEventID(g.m.Q, "a", "close_failed"); ok {
		t.Fatal("a stray session was counted as a failed close")
	}
}

// At a usage wall, a turn that has ended with only background work running, work nothing it owes waits on, is no turn to wait for: the move
// goes, and the next session is told what the close stopped. Work it owes, or a turn still running, holds the move, and the switch says which.
func TestAWallMoveGoesPastBackgroundWorkNothingWaitsOnAndSaysWhatItWaitsFor(t *testing.T) {
	for _, c := range []struct {
		name                string
		kind                string
		bgIdle, owesNothing bool
		moved               bool
		waits               string
	}{
		{"idle, owes nothing", "usage_7d", true, true, true, ""},
		{"idle, owes nothing, early", states.EarlyUsageTrigger, true, true, true, ""},
		{"idle, owes a result", "usage", true, false, false, "background: shell: vite dev"},
		{"mid-turn", "usage", false, true, false, "the turn to end"},
	} {
		g := newTermMoveRig(t)
		g.run.status, g.run.bgIdle, g.d.owesNothing, g.bg = "busy", c.bgIdle, c.owesNothing, "shell: vite dev"
		var startedRecord string
		g.sp.onStart = func(agent string) { startedRecord, _ = db.GetHandoff(g.m.Q, agent) }
		if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: c.kind, Reason: "wall"}, ""); !ok || err != nil {
			t.Fatalf("%s: %v %v", c.name, ok, err)
		}
		if moved := len(g.sp.startedIn) == 1; moved != c.moved {
			t.Fatalf("%s: moved %v, closed %v", c.name, moved, g.pane.handles)
		}
		if c.moved {
			if !strings.Contains(startedRecord, "The move stopped the background work your last session still ran (shell: vite dev)") {
				t.Fatalf("%s: the record omits the work: %q", c.name, startedRecord)
			}
			continue
		}
		s, _ := db.GetSwitch(g.m.Q, "a")
		if s == nil || s.Phase != db.SwitchSaving || s.Waits != c.waits {
			t.Fatalf("%s: switch %+v", c.name, s)
		}
	}
}

func TestASwitchWaitingForTheNoteSaysSoAndTheMoveClearsIt(t *testing.T) {
	g := newTermMoveRig(t)
	hold := true
	g.v.E.NoteHold = func(db.Q, string, string, int64) bool { return hold }
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, "")
	if s, _ := db.GetSwitch(g.m.Q, "a"); s == nil || s.Waits != "its handoff note" {
		t.Fatalf("%+v", s)
	}
	hold = false
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, "")
	if s, _ := db.GetSwitch(g.m.Q, "a"); s == nil || s.Waits != "" {
		t.Fatalf("%+v", s)
	}
}

// An early move past background work nothing waits on asks for the agent's note under its own kind, waits for it, then goes.
func TestAnEarlyMovePastBackgroundWorkWaitsForTheNote(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.status, g.run.bgIdle, g.d.owesNothing, g.bg = "busy", true, true, "shell: vite dev"
	hold, kinds := true, []string{}
	g.v.E.NoteHold = func(_ db.Q, _, kind string, _ int64) bool { kinds = append(kinds, kind); return hold }
	early := HandoffTrigger{Kind: states.EarlyUsageTrigger, Reason: "wall"}
	g.v.PerformHandoff("a", early, "")
	if s, _ := db.GetSwitch(g.m.Q, "a"); s == nil || s.Waits != "its handoff note" || len(g.sp.startedIn) != 0 {
		t.Fatalf("did not wait for the note: %+v", s)
	}
	if len(kinds) != 1 || kinds[0] != states.EarlyUsageTrigger {
		t.Fatalf("asked as %q", kinds)
	}
	hold = false
	g.v.PerformHandoff("a", early, "")
	if len(g.sp.startedIn) != 1 {
		t.Fatal("did not move once the note was in")
	}
}
