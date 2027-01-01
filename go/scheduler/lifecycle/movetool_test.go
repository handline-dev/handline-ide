package lifecycle

import (
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

// A person's move to another tool's account names the model it runs there; the model is written only as the move runs.

// toolMoveRig is newReserveRig with beta another tool's account that runs gpt-5, and a model writer that keeps each write and how
// many sessions had started by then.
func toolMoveRig(t *testing.T) (*termMoveRig, *[]string) {
	t.Helper()
	g, _ := newReserveRig(t)
	g.l.otherTool = map[string][]string{"beta": {"gpt-5"}}
	var writes []string
	g.v.E.WriteModel = func(q db.Q, agent, model, by string) (func() error, string, error) {
		writes = append(writes, model+" by "+by+" after "+strings.Repeat("start ", len(g.sp.startedIn)))
		was := g.l.running
		g.l.running = model
		return func() error { writes = append(writes, "undone"); g.l.running = was; return nil }, "", db.SetMeta(q, db.SettingsByMeta(agent), by)
	}
	return g, &writes
}

// An idle agent moves at the call onto the named account, the model written before the one session that starts there: that session
// runs it, so nothing restarts the agent for it again.
func TestAnIdleAgentsMoveToAnotherToolWritesTheModelBeforeItsOneStart(t *testing.T) {
	g, writes := toolMoveRig(t)
	ok, said, err := g.v.ForceMove("a", "beta", "gpt-5", "human")
	if !ok || err != nil || said != "a moved acct -> beta (forced by human)" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if !slices.Equal(*writes, []string{"gpt-5 by human after "}) || len(g.sp.startedIn) != 1 || g.row(t).Account.String != "beta" {
		t.Fatalf("writes %q started %v on %q", *writes, g.sp.startedIn, g.row(t).Account.String)
	}
	if g.l.lastAccount != "beta" {
		t.Fatalf("started on %q", g.l.lastAccount)
	}
}

// Another tool's account with no model named, or a model it does not run, is refused at the call: nothing is written or ended.
func TestAMoveToAnotherToolWithoutItsModelIsRefused(t *testing.T) {
	g, writes := toolMoveRig(t)
	for model, want := range map[string]string{"": "names the model to run there", "opus": "which does not run opus"} {
		ok, said, _ := g.v.ForceMove("a", "beta", model, "human")
		if ok || !strings.Contains(said, want) {
			t.Errorf("%q: %v %q", model, ok, said)
		}
	}
	if len(*writes) != 0 || len(g.pane.handles) != 0 || len(g.sp.startedIn) != 0 {
		t.Fatalf("a refusal wrote %q, closed %v, started %v", *writes, g.pane.handles, g.sp.startedIn)
	}
}

// A closed agent's move writes the model at once and is owed to its next wake on the named account.
func TestAClosedAgentsMoveToAnotherToolWritesTheModelAndIsOwed(t *testing.T) {
	g, writes := toolMoveRig(t)
	if err := sessiontest.Close(g.m.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	g.run.status = ""
	if ok, said, _ := g.v.ForceMove("a", "beta", "gpt-5", "human"); !ok || said != "a is closed: its next wake starts it on beta (moved by human)" {
		t.Fatalf("%v %q", ok, said)
	}
	if _, owed, _ := db.LastEventID(g.m.Q, "a", MoveOwedKind); !owed || !slices.Equal(*writes, []string{"gpt-5 by human after "}) || len(g.sp.startedIn) != 0 {
		t.Fatalf("owed %v writes %q started %v", owed, *writes, g.sp.startedIn)
	}
}

// A mid-turn agent keeps the move with its model and writes nothing until the move runs at the turn's end; a cancel drops both, and
// move_now with no account runs the kept move with its kept model.
func TestAKeptMoveToAnotherToolWritesItsModelOnlyWhenItRuns(t *testing.T) {
	g, writes := toolMoveRig(t)
	g.run.status = "busy"
	if ok, _, _ := g.v.ForceMove("a", "beta", "gpt-5", "human"); !ok || pending(t, g) == nil {
		t.Fatal("not kept")
	}
	if m, _, _ := db.Meta(g.m.Q, db.MoveModelMeta("a")); m != "gpt-5" || len(*writes) != 0 {
		t.Fatalf("kept model %q, writes %q", m, *writes)
	}
	if ok, _, _ := g.v.CancelMove("a"); !ok {
		t.Fatal("not cancelled")
	}
	if m, _, _ := db.Meta(g.m.Q, db.MoveModelMeta("a")); m != "" || len(*writes) != 0 {
		t.Fatalf("after cancel: kept model %q, writes %q", m, *writes)
	}
	_, _, _ = g.v.ForceMove("a", "beta", "gpt-5", "human")
	g.run.status = "idle"
	if !runPending(t, g) || !slices.Equal(*writes, []string{"gpt-5 by human after "}) || g.row(t).Account.String != "beta" {
		t.Fatalf("at the turn's end: writes %q on %q", *writes, g.row(t).Account.String)
	}
	if m, _, _ := db.Meta(g.m.Q, db.MoveModelMeta("a")); m != "" {
		t.Fatalf("the kept model outlived its move: %q", m)
	}

	g, writes = toolMoveRig(t)
	g.run.status = "busy"
	_, _, _ = g.v.ForceMove("a", "beta", "gpt-5", "human")
	stops := 0
	if ok, said, _ := g.v.MoveNow("a", "", "", "human", func() error { stops++; return nil }); !ok || stops != 1 {
		t.Fatalf("move_now: %v %q", ok, said)
	}
	g.v.E.NoteWritten = func(string) bool { return true }
	g.run.status = "idle"
	if !runPending(t, g) || !slices.Equal(*writes, []string{"gpt-5 by human after "}) || g.row(t).Account.String != "beta" {
		t.Fatalf("move_now's kept model: writes %q on %q", *writes, g.row(t).Account.String)
	}
}

// A kept move that cannot run at the turn's end leaves move_failed and writes no model: the agent stays on its account and tool.
func TestAKeptMoveToAnotherToolThatFailsWritesNoModel(t *testing.T) {
	g, writes := toolMoveRig(t)
	g.run.status = "busy"
	_, _, _ = g.v.ForceMove("a", "beta", "gpt-5", "human")
	g.l.otherTool["beta"] = nil // its tool no longer lists the model
	g.run.status = "idle"
	if !runPending(t, g) {
		t.Fatal("not judged at the turn's end")
	}
	if p := lastPayload(t, g, db.MoveFailedKind); p == nil || len(*writes) != 0 || len(g.pane.handles) != 0 || len(g.sp.startedIn) != 0 {
		t.Fatalf("move_failed %v writes %q closed %v started %v", p, *writes, g.pane.handles, g.sp.startedIn)
	}
}

// A handoff of the daemon's that comes before the turn's end takes a kept move to another tool's account with its model.
func TestADaemonHandoffTakesAKeptMoveToAnotherToolWithItsModel(t *testing.T) {
	g, writes := toolMoveRig(t)
	g.run.status = "busy"
	_, _, _ = g.v.ForceMove("a", "beta", "gpt-5", "human")
	g.run.status = "idle"
	if ok, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if !slices.Equal(*writes, []string{"gpt-5 by human after "}) || g.l.lastAccount != "beta" {
		t.Fatalf("writes %q started on %q", *writes, g.l.lastAccount)
	}
	if m, _, _ := db.Meta(g.m.Q, db.MoveModelMeta("a")); m != "" {
		t.Fatalf("the kept model outlived its move: %q", m)
	}
}

// An agent parked until its limit resets, moved to another tool's account, wakes now and waits at no limit.
func TestAMoveOfAnAgentParkedAtItsLimitWakesItNow(t *testing.T) {
	g, _ := toolMoveRig(t)
	g.l.dest, g.l.why = "", "no account can take one more agent"
	if _, err := g.v.PerformHandoff("a", HandoffTrigger{Kind: "usage", Reason: "wall"}, ""); err != nil {
		t.Fatal(err)
	}
	if w := limitOf(t, g); w == nil {
		t.Fatalf("not waiting: %+v", g.row(t))
	}
	if ok, said, _ := g.v.ForceMove("a", "beta", "gpt-5", "human"); !ok {
		t.Fatalf("refused: %q", said)
	}
	if yes, err := g.m.WouldWake(g.row(t)); !yes || err != nil {
		t.Fatalf("no wake: %v %+v", err, g.row(t))
	}
	if w := limitOf(t, g); w != nil {
		t.Fatalf("still waiting: %+v", w)
	}
}
