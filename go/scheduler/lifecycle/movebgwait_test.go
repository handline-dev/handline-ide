package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

const xcodeLine = `W=/x; xcodebuild test -project $W/a.xcodeproj > $L 2>&1`

// bgWaitRig is a terminal agent at its wall, idle with background work its task waits on, on a clock the test moves.
func bgWaitRig(t *testing.T) (*termMoveRig, *int64) {
	g := newTermMoveRig(t)
	clock := int64(1_000_000)
	g.m.Now = func() int64 { return clock }
	g.run.status, g.run.bgIdle, g.d.owesNothing, g.bg, g.bgLine = "busy", true, false, "xcodebuild test", xcodeLine
	return g, &clock
}

func TestMoveNowDoesNotCloseANewTurnDuringItsProbe(t *testing.T) {
	g, _ := bgWaitRig(t)
	if _, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); err != nil {
		t.Fatal(err)
	}
	g.v.E.BackgroundWork = func(q db.Q, agent string) Background {
		if err := sessionstate.TurnStarted(q, agent, 0); err != nil {
			t.Fatal(err)
		}
		return Background{Words: "build", Lines: "build"}
	}
	ok, said, err := g.v.MoveNow("a", "", "", "p1", func() error { t.Fatal("stopped a new turn"); return nil })
	if err != nil || ok || !strings.Contains(said, "session changed") || len(g.pane.handles) != 0 || len(g.sp.startedIn) != 0 {
		t.Fatalf("ok=%v said=%q closed=%v started=%v err=%v", ok, said, g.pane.handles, g.sp.startedIn, err)
	}
	if row := g.row(t); row.State != "RUNNING" {
		t.Fatalf("row=%+v", row)
	}
}

func pastBackgroundEvents(t *testing.T, g *termMoveRig) []string {
	t.Helper()
	ids, err := db.IDs(g.m.Q, "SELECT id FROM events WHERE agent = 'a' AND kind = ?", MovedPastBackgroundKind)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, id := range ids {
		var p string
		g.m.Q.QueryRow("SELECT payload FROM events WHERE id = ?", id).Scan(&p)
		out = append(out, p)
	}
	return out
}

// A wall move waits on background work as long as it runs, with no note asked and nothing told. The switch names the job in words.
func TestAWallMoveWaitsOnBackgroundWorkAsLongAsItRuns(t *testing.T) {
	g, clock := bgWaitRig(t)
	g.v.E.NoteHold = func(db.Q, string, string, int64) bool { t.Fatal("asked for the note"); return false }
	wall := HandoffTrigger{Kind: "usage", Reason: "wall"}
	g.v.PerformHandoff("a", wall, "")
	if s, _ := db.GetSwitch(g.m.Q, "a"); s == nil || s.Waits != "background: xcodebuild test" {
		t.Fatalf("the wait in words: %+v", s)
	}
	*clock += 86400
	g.v.PerformHandoff("a", wall, "")
	if len(g.sp.startedIn) != 0 || len(pastBackgroundEvents(t, g)) != 0 || len(g.run.told) != 0 {
		t.Fatalf("went past the work: started %v, told %v", g.sp.startedIn, g.run.told)
	}
}

// Move now on a wall move waiting on background work moves at once, with no note asked, and says so; with nowhere to go it refuses why.
func TestMoveNowOnAMoveWaitingOnBackgroundWorkMovesAtOnce(t *testing.T) {
	g, clock := bgWaitRig(t)
	g.v.E.NoteHold = func(db.Q, string, string, int64) bool { t.Fatal("a person's move asked for a note"); return true }
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, "")
	if s, _ := db.GetSwitch(g.m.Q, "a"); s == nil || s.Phase != db.SwitchSaving {
		t.Fatalf("%+v", s)
	}
	*clock += 601
	var startedRecord string
	g.sp.onStart = func(agent string) { startedRecord, _ = db.GetHandoff(g.m.Q, agent) }
	stop := func() error { t.Fatal("an idle agent's turn was stopped"); return nil }
	ok, said, err := g.v.MoveNow("a", "", "", "p1", stop)
	if !ok || err != nil || !strings.Contains(said, "-> beta") || len(g.sp.startedIn) != 1 || g.row(t).Account.String != "beta" {
		t.Fatalf("%v %q %v, started %v", ok, said, err, g.sp.startedIn)
	}
	ev := strings.Join(pastBackgroundEvents(t, g), "\n")
	for _, want := range []string{`"by": "p1"`, `"waited_s": 601`, `"jobs": "xcodebuild test"`} {
		if strings.Count(ev, want) != 1 {
			t.Fatalf("one event with %s: %s", want, ev)
		}
	}
	if !strings.Contains(startedRecord, "The move stopped the background work your last session still ran ("+xcodeLine+")") {
		t.Fatalf("the next session's record lacks the work: %q", startedRecord)
	}

	g, _ = bgWaitRig(t)
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, "")
	g.l.dest, g.l.why = "", "no account has room"
	ok, said, err = g.v.MoveNow("a", "", "", "p1", stop)
	if ok || err != nil || !strings.Contains(said, "no account has room") || len(g.sp.startedIn) != 0 || len(g.pane.handles) != 0 {
		t.Fatalf("%v %q %v", ok, said, err)
	}
}

// A move off an account that cannot be used waits on the work too, and Move now with no account named ends it and moves the same way.
func TestMoveNowOffAnUnusableAccountEndsTheBackgroundWork(t *testing.T) {
	for _, kind := range []string{PausedTrigger, EndedTrigger} {
		g, clock := bgWaitRig(t)
		if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: kind, Reason: kind}, "beta"); !ok || err != nil {
			t.Fatalf("%s: %v %v", kind, ok, err)
		}
		if s, _ := db.GetSwitch(g.m.Q, "a"); s == nil || s.Cause != kind || s.Waits != "background: xcodebuild test" {
			t.Fatalf("%s: %+v", kind, s)
		}
		*clock += 601
		ok, said, err := g.v.MoveNow("a", "", "", "p1", func() error { t.Fatal("an idle agent's turn was stopped"); return nil })
		if !ok || err != nil || len(g.sp.startedIn) != 1 || g.row(t).Account.String != "beta" {
			t.Fatalf("%s: %v %q %v, started %v", kind, ok, said, err, g.sp.startedIn)
		}
		if ev := strings.Join(pastBackgroundEvents(t, g), "\n"); !strings.Contains(ev, `"waited_s": 601`) {
			t.Fatalf("%s: the wait from its start: %s", kind, ev)
		}
	}
}

// Move now goes past the work only while the agent is idle with it: once a turn has begun, nothing is closed under it and the move
// already under way is said.
func TestMoveNowMidTurnIsNoMovePastBackgroundWork(t *testing.T) {
	g, _ := bgWaitRig(t)
	g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, "")
	g.run.bgIdle = false // a turn began since
	stopped := false
	ok, said, err := g.v.MoveNow("a", "beta", "", "p1", func() error { stopped = true; return nil })
	if ok || err != nil || stopped || len(g.sp.startedIn) != 0 || len(g.pane.handles) != 0 || !strings.Contains(said, "already switching") {
		t.Fatalf("%v %q %v stopped %v started %v", ok, said, err, stopped, g.sp.startedIn)
	}
}
