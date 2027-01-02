package lifecycle

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/staymove"
)

// moveLaunch is the room test: the account it names, or why none has room.
type moveLaunch struct {
	fakeLaunch
	dest, why string
	excluded  map[string]string
	roomOn    string
	// next is the room test once a start has failed, closest and pastFit the answers past the room test, wait what holds a wake back.
	next            func(exclude map[string]string) string
	closest         string
	excludedClosest map[string]string
	pastFit         string
	wait            *WakeWait
	lastAccount     string
	lastWhy         string // the start's cause, as CommandFor was given it
	q               db.Q
	asked           int
	fitOnly         []bool // whether each pick was PlaceFit
	// otherTool is the accounts of another tool than the agent's, and runs the models they run (Launcher.CanChooseModel's own test
	// judges them for real): a move there names one of them.
	otherTool map[string][]string
	running   string // the model the agent runs, as the move's writer last wrote it
}

func (l *moveLaunch) Place(_ string, ex map[string]string, _ Asker) (string, string) {
	return l.place(ex, anyRoom)
}
func (l *moveLaunch) PlaceFit(_ string, ex map[string]string) (string, string) {
	return l.place(ex, fitsOnly)
}

// anyRoom and fitsOnly say which pick the mover asked: Place, or PlaceFit.
const anyRoom, fitsOnly = false, true

func (l *moveLaunch) place(ex map[string]string, fitOnly bool) (string, string) {
	l.excluded = ex
	l.fitOnly = append(l.fitOnly, fitOnly)
	if l.asked++; l.asked > 1 && l.next != nil {
		return l.next(ex), l.why
	}
	return l.dest, l.why
}
func (l *moveLaunch) Closest(_ string, ex map[string]string) string {
	l.excludedClosest = ex
	return l.closest
}

// FullWait is the wait's window on whichever account is asked about.
func (l *moveLaunch) FullWait(_, acct string) *WakeWait {
	if l.wait == nil {
		return nil
	}
	w := *l.wait
	w.Account = acct
	return &w
}
func (l *moveLaunch) LimitChoices(_ string, ex map[string]string, noSwitch bool) LimitChoices {
	l.excludedClosest = ex
	if noSwitch || l.closest == "" {
		return LimitChoices{}
	}
	return LimitChoices{Accounts: []string{l.closest}}
}
func (l *moveLaunch) CanChoose(string, string) Verdict { return verdictOf(l.roomOn + l.pastFit) }
func (l *moveLaunch) CanChooseModel(agent, acct, model string, _ *RunsAs) Verdict {
	runs, other := l.otherTool[acct]
	if model == "" {
		model = l.running
	}
	switch {
	case other && model == "":
		return Verdict{Why: "is a Codex account: a move to Codex names the model to run there"}
	case (other || model != "") && !slices.Contains(runs, model):
		return Verdict{Why: "is a Codex account, which does not run " + model}
	}
	return l.CanChoose(agent, acct)
}
func (l *moveLaunch) WakeWait(db.Q, string, *db.AgentState) *WakeWait { return l.wait }
func (l *moveLaunch) DescribeWakeWait(*WakeWait) string               { return "held back" }
func (l *moveLaunch) CommandFor(agent, account, why, by string) (string, error) {
	l.lastAccount, l.lastWhy = account, why
	return l.fakeLaunch.CommandFor(agent, account, why, by)
}
func (l *moveLaunch) CanTake(string, string, Asker) Verdict { return verdictOf(l.roomOn) }

// verdictOf is a CanTake answer from a fake's why, OK when it is "".
func verdictOf(why string) Verdict { return Verdict{OK: why == "", Why: why} }

type moveRig struct {
	m      *Manager
	l      *moveLaunch
	v      *Mover
	bg     string // the background work as a person reads it
	bgLine string // as it was started, "" for bg
}

// newMoveRigOn is the mover over a manager that is already set up.
func newMoveRigOn(m *Manager, l *moveLaunch) *moveRig {
	rig := &moveRig{m: m, l: l}
	rig.v = &Mover{M: m, E: MoveEnv{
		Reading:         func(db.Q, string) (string, string, bool) { return "acct", "recorded", true },
		Windows:         func(string, string) Windows { return Windows{} },
		ColdStartPct:    func(db.Q) *float64 { return nil },
		AtLimit:         func(db.Q, string) (int64, bool) { return 0, false },
		NoteHold:        func(db.Q, string, string, int64) bool { return false },
		BackgroundWork:  rig.background,
		LimitDialogOpen: func(string) bool { return false },
		ContextUse:      func(db.Q, string) (int, int) { return 190000, 200000 },
		MeasureForget:   func(db.Q, string) {},
		StayOrMove:      func(staymove.Situation) (bool, string) { return true, "" },
		WakeAfter:       func(_ string, short, _, now int64) int64 { return now + 1000 },
	}}
	rig.v.BindClose()
	return rig
}

func (g *moveRig) background(db.Q, string) Background {
	if g.bgLine != "" {
		return Background{Words: g.bg, Lines: g.bgLine}
	}
	return Background{Words: g.bg, Lines: g.bg}
}

func (g *moveRig) row(t *testing.T) *db.AgentState {
	t.Helper()
	row, err := db.GetAgentState(g.m.Q, "a")
	if err != nil || row == nil {
		t.Fatalf("%v", err)
	}
	return row
}

func TestADeferredHandoffThreeTicksRunningLeavesTheCountersAtZero(t *testing.T) {
	g := newTermMoveRig(t)
	for _, c := range []struct {
		name  string
		setup func()
	}{
		{"mid-turn", func() { g.run.status = "busy" }},
		{"note hold", func() { g.run.status = "idle"; g.v.E.NoteHold = func(db.Q, string, string, int64) bool { return true } }},
	} {
		c.setup()
		for i := 0; i < 3; i++ {
			if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); !ok || err != nil {
				t.Fatalf("%s round %d: %v %v", c.name, i, ok, err)
			}
		}
		row := g.row(t)
		if row.StopTries != 0 || row.State == states.Handoff || len(g.pane.handles) != 0 {
			t.Fatalf("%s: %+v closed %v", c.name, row, g.pane.handles)
		}
		if h, _ := sessionstate.CurrentEnd(g.m.Q, "a"); h != nil {
			t.Fatalf("%s: a handoff row was started", c.name)
		}
		if _, _, waits, _ := db.NoteWait(g.m.Q, "a"); waits != (c.name == "note hold") {
			t.Fatalf("%s: note wait kept %v", c.name, waits)
		}
	}
}

func TestAWakeWaitsOnItsWallOnlyForAResetWithinThePromptCachesLife(t *testing.T) {
	at := func(g *termMoveRig, resetIn int64) Windows {
		return Windows{ShortReset: g.m.now() + resetIn, ShortS: 5 * 3600}
	}
	rig := func() *termMoveRig {
		g := newTermMoveRig(t)
		g.v.E.StayOrMove = staymove.Decide
		dear := 40.0 // a cold start measured dearer than the cache lives: 2h of a 5h window, so T is the cache's hour
		g.v.E.ColdStartPct = func(db.Q) *float64 { return &dear }
		return g
	}
	g := rig()
	// Nothing is queued for it: only the wake asks for it. 50m is past the 39m default and within the measured T.
	g.v.E.Windows = func(string, string) Windows { return at(g, 50*60) }
	if dest, why, _ := g.v.MovePlan("a", "usage", true); dest != "" || !strings.HasSuffix(why, "cheaper to wait") {
		t.Fatalf("a reset within the cache's life is waited for: %q %q", dest, why)
	}
	g.v.E.Windows = func(string, string) Windows { return at(g, 90*60) }
	if dest, why, _ := g.v.MovePlan("a", "usage", true); dest != "beta" {
		t.Fatalf("past it, the wake moves at once, though the cold start costs more: %q %q", dest, why)
	}
	if dest, why, _ := g.v.MovePlan("a", "usage", false); dest != "" || !strings.HasPrefix(why, "no work is waiting") {
		t.Fatalf("a live agent with nothing waiting stays: %q %q", dest, why)
	}
	// Its last turn ended 20 minutes ago, by either kind of turn end: by a reset 50 minutes off the cache is cold, so waiting saves nothing.
	for _, end := range []string{"Stop", "StopFailure"} {
		g := rig()
		db.AddEventAt(g.m.Q, g.m.now()-20*60, "a", end)
		g.v.E.Windows = func(string, string) Windows { return at(g, 50*60) }
		if dest, why, _ := g.v.MovePlan("a", "usage", true); dest != "beta" {
			t.Fatalf("after a %s, a session whose cache is cold by the reset waited: %q %q", end, dest, why)
		}
	}
}

func TestAMoveLeavesOutTheAccountItJustLeftUntilItResets(t *testing.T) {
	g := newTermMoveRig(t)
	db.AddEvent(g.m.Q, "a", "moved_account", db.KV{K: "from", V: "gamma"}, db.KV{K: "to", V: "acct"})
	g.v.E.Windows = func(acct, _ string) Windows {
		if acct == "gamma" {
			return Windows{ShortReset: g.m.now() + 600}
		}
		return Windows{}
	}
	if dest, _, err := g.v.MovePlan("a", "usage", false); err != nil || dest != "beta" {
		t.Fatalf("%q %v", dest, err)
	}
	if _, left := g.l.excluded["gamma"]; !left {
		t.Fatalf("the account it just left was a candidate: %v", g.l.excluded)
	}
	// once that account has reset it is a place to go again
	g.v.E.Windows = func(string, string) Windows { return Windows{} }
	g.v.MovePlan("a", "usage", false)
	if _, left := g.l.excluded["gamma"]; left {
		t.Fatalf("still excluded after its reset: %v", g.l.excluded)
	}
}

func TestAForcedMoveTheRoomTestRefusesLeavesTheSessionAndTheRecordAlone(t *testing.T) {
	g := newTermMoveRig(t)
	db.SetHandoff(g.m.Q, "a", "earlier record")
	g.l.roomOn = "has no free slot"
	if ok, _ := g.v.PerformHandoff("a", HandoffTrigger{Kind: "forced", Reason: "by hand"}, "beta"); ok {
		t.Fatal("reported as done")
	}
	row := g.row(t)
	if len(g.pane.handles) != 0 || g.run.status == "" || row.State != states.Idle {
		t.Fatalf("closed %v %+v", g.pane.handles, row)
	}
	if h, _ := db.GetHandoff(g.m.Q, "a"); h != "earlier record" {
		t.Fatalf("record %q", h)
	}
}

func TestAnOwedClearIsForcedThroughWhenItsTimeIsUpAndTheRecordSaysWhatWasCutOff(t *testing.T) {
	g := newTermMoveRig(t)
	g.bg = "npm test"
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "context", Reason: "full"}, "")
	if err := db.SetCursor(g.m.Q, "clear_owed:a", g.m.now()-states.BgGraceS-1); err != nil {
		t.Fatal(err)
	}
	if owed, _ := g.v.SettleOwedClear("a"); !owed || len(g.pane.handles) != 1 {
		t.Fatalf("owed %v closed %v", owed, g.pane.handles)
	}
	if h, _ := db.GetHandoff(g.m.Q, "a"); !strings.Contains(h, "Cut off by the clear") || !strings.Contains(h, "npm test") {
		t.Fatalf("record %q", h)
	}
}

func (g *moveRig) account(t *testing.T, name string, loggedIn bool) {
	t.Helper()
	dir := filepath.Join(teamtest.AccountDir(t, g.m.Home, name), ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if loggedIn {
		os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte("{}"), 0o600)
	}
}

func TestAForcedMoveIsRefusedForAnAccountThatCannotTakeItAndNothingIsEnded(t *testing.T) {
	g := newTermMoveRig(t)
	g.account(t, "beta", true)
	g.account(t, "acct", true)
	for _, c := range []struct{ dest, want string }{
		{"nowhere", "account 'nowhere' does not exist"},
		{"acct", "a is already on acct"},
	} {
		if ok, said, err := g.v.ForceMove("a", c.dest, "", "human"); ok || err != nil || said != c.want {
			t.Errorf("%s: %v %q %v", c.dest, ok, said, err)
		}
	}
	g.l.roomOn = "has no free slot"
	if ok, said, _ := g.v.ForceMove("a", "beta", "", "human"); ok || said != "beta has no free slot - not moving a there" {
		t.Fatalf("%v %q", ok, said)
	}
	_ = sessiontest.Set(g.m.Q, "a", states.Stalled, 0, "x")
	g.l.roomOn = ""
	if ok, said, _ := g.v.ForceMove("a", "beta", "", "human"); ok || said != "a is STALLED" {
		t.Fatalf("%v %q", ok, said)
	}
	if len(g.pane.handles) != 0 || len(g.sp.startedIn) != 0 {
		t.Fatalf("a refusal ended or started a session: %v %v", g.pane.handles, g.sp.startedIn)
	}
}

func TestAForcedMoveEndsTheSessionStartsItOnTheOtherAccountAndRecordsWhoDidIt(t *testing.T) {
	g := newTermMoveRig(t)
	g.account(t, "beta", true)
	ok, said, err := g.v.ForceMove("a", "beta", "", "human (screen)")
	if !ok || err != nil || said != "a moved acct -> beta (forced by human (screen))" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(g.pane.handles) != 1 || len(g.sp.startedIn) != 1 || g.row(t).Account.String != "beta" {
		t.Fatalf("closed %v opened %+v %+v", g.pane.handles, g.sp.startedIn, g.row(t))
	}
	var payload string
	if err := g.m.Q.QueryRow("SELECT payload FROM events WHERE agent = 'a' AND kind = 'forced_move'").Scan(&payload); err != nil || !strings.Contains(payload, `"by": "human (screen)"`) && !strings.Contains(payload, `"by":"human (screen)"`) {
		t.Fatalf("%q %v", payload, err)
	}
}

func TestAForcedMoveOfAClosedAgentIsOwedToItsNextWake(t *testing.T) {
	g := newTermMoveRig(t)
	g.account(t, "beta", true)
	sessiontest.Close(g.m.Q, "a", "sess-1")
	g.run.status = ""
	was := g.row(t).State
	ok, said, err := g.v.ForceMove("a", "beta", "", "human")
	if !ok || err != nil || said != "a is closed: its next wake starts it on beta (moved by human)" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if owed := g.m.moveOwed("a", g.row(t)); owed == nil || owed.NextAccount != "beta" || len(g.sp.startedIn) != 0 {
		t.Fatalf("owed %+v opened %v", owed, g.sp.startedIn)
	}
	// With nothing waiting no start is owed: the agent keeps its state and the tick has nothing to try.
	row := g.row(t)
	if cause, err := g.m.ClosedWakeCause("a", row); err != nil || cause != nil || row.State != was {
		t.Fatalf("cause %+v %v, state %s was %s", cause, err, row.State, was)
	}
	if kind, what, err := g.m.StartOrWakeNeeded("a", row); err != nil || kind != "" {
		t.Fatalf("owed %q %q %v", kind, what, err)
	}
}

// A closed agent's owed move is no end under way: a restart is owed with it, and a second move replaces it and keeps the restart.
func TestAClosedAgentsOwedMoveTakesARestartAndASecondMove(t *testing.T) {
	g := newTermMoveRig(t)
	const loggedIn = true
	g.account(t, "beta", loggedIn)
	g.account(t, "gamma", loggedIn)
	sessiontest.Close(g.m.Q, "a", "sess-1")
	g.run.status = ""
	if ok, said, err := g.v.ForceMove("a", "beta", "", "human"); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	g.m.oweRestart("a", &owedRestart{By: "human", Cause: "restart"})
	row := g.row(t)
	if g.m.restartOwed("a", row) == nil || g.m.moveOwed("a", row).NextAccount != "beta" {
		t.Fatalf("restart %v move %v", g.m.restartOwed("a", row), g.m.moveOwed("a", row))
	}
	ok, said, err := g.v.ForceMove("a", "gamma", "", "human")
	if !ok || err != nil || said != "a is closed: its next wake starts it on gamma (moved by human)" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	row = g.row(t)
	if g.m.restartOwed("a", row) == nil || g.m.moveOwed("a", row).NextAccount != "gamma" {
		t.Fatalf("restart %v move %v", g.m.restartOwed("a", row), g.m.moveOwed("a", row))
	}
}

// A person's close or Stop of a closed agent finds no start under way in its owed move, which stays.
func TestAPersonsCloseOfAClosedAgentKeepsItsOwedMove(t *testing.T) {
	g := newTermMoveRig(t)
	const loggedIn = true
	g.account(t, "beta", loggedIn)
	sessiontest.Close(g.m.Q, "a", "sess-1")
	g.run.status = ""
	if ok, said, err := g.v.ForceMove("a", "beta", "", "human"); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	g.d.waitingMsg = ""
	if stopped, err := g.m.stopStartingWake("a", "human"); err != nil || stopped {
		t.Fatalf("stopped %v %v", stopped, err)
	}
	ok, said, err := g.m.CloseAgent("a", SessionStatus{SessionID: "sess-1"}, CloseOpts{Person: true, By: "human"})
	if ok || err != nil || said != "no session process; nothing to close" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if owed := g.m.moveOwed("a", g.row(t)); owed == nil || owed.NextAccount != "beta" {
		t.Fatalf("owed %v", owed)
	}
}

// While a wake launches the moved agent its end still only names the account, and a person's Stop must be kept for that start.
func TestAPersonsStopReachesTheStartThatTakesAnOwedMove(t *testing.T) {
	g := newTermMoveRig(t)
	const loggedIn = true
	g.account(t, "beta", loggedIn)
	sessiontest.Close(g.m.Q, "a", "sess-1")
	g.run.status = ""
	if ok, said, err := g.v.ForceMove("a", "beta", "", "human"); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	end, err := sessionstate.CurrentEnd(g.m.Q, "a")
	if err != nil || end == nil {
		t.Fatalf("%+v %v", end, err)
	}
	if kept, err := sessionstate.BeginWakeLaunch(g.m.Q, db.WakeLaunch{Agent: "a", ID: "launch", At: g.m.now()}, end); err != nil || !kept {
		t.Fatalf("%v %v", kept, err)
	}
	if err := sessionstate.Up(g.m.Q, "a"); err != nil {
		t.Fatal(err)
	}
	if stopped, err := g.m.stopStartingWake("a", "human"); err != nil || !stopped {
		t.Fatalf("stopped %v %v", stopped, err)
	}
}

// The move ends a wait at the limit: the park stands, due now, for the wake that takes the move.
func TestAForcedMoveOfAClosedAgentParkedAtItsLimitBringsItsWakeForward(t *testing.T) {
	g := newTermMoveRig(t)
	const loggedIn = true
	g.account(t, "beta", loggedIn)
	sessiontest.Close(g.m.Q, "a", "sess-1")
	g.run.status = ""
	if err := sessionstate.HandedOff(g.m.Q, "a", g.m.now()+3600, verdict.ParkWall, "parked"); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := g.v.ForceMove("a", "beta", "", "human"); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if row := g.row(t); row.State != states.Parked || row.WakeAt.Int64 > g.m.now() {
		t.Fatalf("%+v", row)
	}
}

// A trigger deferred behind a running turn holds messages from that moment; the row opening ends the hold's mark.
func TestADeferredTriggerHoldsMessagesFromTheMomentItIsDeferredUntilItsRowOpens(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.status = "busy"
	if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if held, _ := db.RestartHeld(g.m.Q, "a", g.m.now()); !held {
		t.Fatal("not held while the trigger is deferred")
	}
	if held, _ := db.RestartHeld(g.m.Q, "a", g.m.now()+db.NoteWaitStaleS+1); held {
		t.Fatal("a deferral held past the ceiling")
	}
	g.run.status = "idle"
	if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if v, _ := db.Cursor(g.m.Q, "handoff_deferred:a"); v != 0 {
		t.Fatal("the deferred mark is kept after the row opened")
	}
}

func TestAParkIsByHandFirstThenMovingThenAWall(t *testing.T) {
	for _, c := range []struct {
		kind  string
		short bool
		want  verdict.ParkReason
	}{
		{states.ByHandMark, true, verdict.ParkByHand}, {states.ByHandMark, false, verdict.ParkByHand},
		{"usage", true, verdict.ParkMoving}, {"forced", true, verdict.ParkMoving},
		{"usage", false, verdict.ParkWall}, {"usage_7d", false, verdict.ParkWall}, {"context", false, verdict.ParkNone},
		// A move short of the wall that did not happen is no wall to wait out: the park wakes it at once from its record.
		{states.EarlyUsageTrigger, false, verdict.ParkNone},
		// A move short of the wall that did not happen is no wall to wait out: the park wakes it at once from its record.
		{states.EarlyUsageTrigger, false, verdict.ParkNone},
	} {
		if got := parkReason(c.kind, c.short); got != c.want {
			t.Errorf("%s short=%v: %q, want %q", c.kind, c.short, got, c.want)
		}
	}
}

// A usage move goes only where the agent fits: with none, a walled agent waits for its reset and is not moved where it would not
// last. A move off an account it cannot run on takes the most room.
func TestAUsageMoveGoesOnlyWhereItFitsAndAMoveOffAnUnusableAccountTakesTheMostRoom(t *testing.T) {
	for _, kind := range []string{"usage", "usage_7d", PausedTrigger, LoginTrigger, EndedTrigger} {
		g := newTermMoveRig(t)
		g.l.dest, g.l.why = "", "no account fits"
		const starting = true
		dest, _ := g.v.plan("a", kind, starting)
		if want := !outTrigger(kind); len(g.l.fitOnly) != 1 || g.l.fitOnly[0] != want {
			t.Fatalf("%s: asked fitOnly %v, want %v", kind, g.l.fitOnly, want)
		}
		if usageTrigger(kind) && dest != "" {
			t.Fatalf("%s with no account that fits: moved to %q, want a wait for the reset", kind, dest)
		}
	}
}

func TestAPauseIsAMoveOffAnAccountThatCannotBeUsed(t *testing.T) {
	if !MovableTrigger(PausedTrigger) || !outTrigger(PausedTrigger) || outTrigger("usage") {
		t.Fatal("a pause moves its agents at once, with no stay-or-move weighing and no handoff interval")
	}
}

// A move whose pick names the account it is on stays there.
func TestAMoveThePickKeepsOnItsAccountStays(t *testing.T) {
	g := newTermMoveRig(t)
	g.l.dest = "acct"
	const starting = true
	dest, why, err := g.v.MovePlan("a", "usage", starting)
	if err != nil || dest != "" || !strings.Contains(why, "still the place for it") {
		t.Fatalf("%q %q %v", dest, why, err)
	}
}
