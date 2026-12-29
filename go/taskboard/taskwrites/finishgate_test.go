package taskwrites

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
)

// gate is what the finish gate decides for the worker's finish of task id to the lander, its change read as s.
func (e *screenEnv) gate(id int, s screenRead, record bool) gate {
	e.t.Helper()
	tx, err := e.d.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	g, err := finishGate(tx, int64(id), e.worker, e.lander, s, record, "")
	if err != nil {
		e.t.Fatal(err)
	}
	return g
}

// okAt records task id Ready for ch and the founder's OK of it.
func (e *screenEnv) okAt(id int, ch gitrun.Change) {
	e.t.Helper()
	if err := db.AddReady(e.d, int64(id), e.worker, e.lander, 0, changeFields(ch.ID, ch.Tip)...); err != nil {
		e.t.Fatal(err)
	}
	if err := db.AddVerdict(e.d, int64(id), "p1", db.VerdictOK, 0, changeFields(ch.ID, ch.Tip)...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *screenEnv) read(id int) screenRead {
	return readScreen(e.d, e.home, e.worker, int64(id), e.lander, "", nil)
}

// Each outcome of the finish gate: work with nothing due goes on; a story's sub-task or screen work that is no fix is Ready; a screen
// fix with its record takes an automatic OK; a change an OK holds for goes on held; a handoff to another agent is no finish.
func TestTheFinishGateDecidesEachFinish(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(1)
	if g := e.gate(1, e.read(1), noRecord); g.kind != gateGo || g.landBy != e.lander {
		t.Fatalf("daemon work: %+v", g)
	}
	tx, _ := e.d.Begin()
	if g, err := finishGate(tx, 1, e.worker, e.worker, screenRead{}, noRecord, ""); err != nil || g != (gate{}) {
		t.Fatalf("a handoff to another agent: %+v %v", g, err)
	}
	_ = tx.Rollback()

	e.git("checkout", "-q", "main")
	e.draft(2)
	e.edit("go/a.go", 1, 2, "draft")
	e.commit(2)
	if g := e.gate(2, e.read(2), noRecord); g.kind != gateReady || g.why != "" || g.landBy != e.lander {
		t.Fatalf("a story's sub-task: %+v", g)
	}

	e.git("checkout", "-q", "main")
	e.task(3)
	e.edit("apps/web/src/a.tsx", 10, 12, "fix")
	e.commit(3)
	s := e.read(3)
	if g := e.gate(3, s, withRecord); g.kind != gateAuto {
		t.Fatalf("a screen fix with its record: %+v", g)
	}
	if g := e.gate(3, s, noRecord); g.kind != gateReady || g.why == "" {
		t.Fatalf("a screen fix with no record: %+v", g)
	}
	e.okAt(3, s.change)
	if g := e.gate(3, e.read(3), noRecord); g.kind != gateHeld || g.landBy != e.lander {
		t.Fatalf("an OK'd change: %+v", g)
	}
}

func TestNoScreenDecision(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	tx, err := e.d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	s := screenRead{screen: true, read: true}
	decide := func(by string) gate {
		g, err := dueGate(tx, 1, nil, s, noRecord, "nothing draws", by)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	if g := decide(e.worker); g.kind != gateAuto || !g.noScreen {
		t.Fatalf("no drawing: %+v", g)
	}
	s.drawing = true
	if g := decide(e.worker); g.kind != gateReady {
		t.Fatalf("drawing without check: %+v", g)
	}
	if err := addScreenCheck(tx, 1, e.worker, checkAsked, "gp/checker", db.KV{K: "no_screen", V: "nothing draws"}); err != nil {
		t.Fatal(err)
	}
	if g := decide("gp/checker"); g.kind != gateAuto || !g.noScreen {
		t.Fatalf("checker passed: %+v", g)
	}
	if g := decide(e.worker); g.kind != gateReady {
		t.Fatalf("maker cannot pass: %+v", g)
	}
	if g, err := dueGate(tx, 1, nil, s, withRecord, "", "gp/checker"); err != nil || g.kind != gateReady {
		t.Fatalf("picture pass: %+v %v", g, err)
	}
	s.unread = true
	if g := decide("gp/checker"); g.kind != gateReady {
		t.Fatalf("unread: %+v", g)
	}
}

func TestNoScreenKeepsDraftAndVerdictRules(t *testing.T) {
	e := newScreenEnv(t)
	e.draft(1)
	e.task(2)
	e.task(3)
	tx, err := e.d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	s := screenRead{screen: true, read: true}
	if g, err := dueGate(tx, 1, nil, s, noRecord, "unchanged", e.worker); err != nil || g.kind != gateReady {
		t.Fatalf("draft: %+v %v", g, err)
	}
	if g, err := dueGate(tx, 2, &db.Review{Redo: 1}, s, noRecord, "unchanged", e.worker); err != nil || g.kind != gateReady {
		t.Fatalf("sent back: %+v %v", g, err)
	}
	s.held.Holds = true
	if g, err := dueGate(tx, 3, nil, s, noRecord, "unchanged", e.worker); err != nil || g.kind != gateHeld {
		t.Fatalf("held: %+v %v", g, err)
	}
}

// A verdict that changes between the read of the change (landok.Holds) and the write is not trusted: the finish is Ready for the founder.
func TestAnOKThatChangedWhileTheChangeWasReadIsReady(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	ch := e.read(1).change
	e.okAt(1, ch)
	s := e.read(1)
	if !s.held.Holds {
		t.Fatalf("read: %+v", s.held)
	}
	if err := db.AddVerdict(e.d, 1, db.AutoVerdictBy, db.VerdictOK, 0, db.KV{K: "content", V: "other"}, db.KV{K: "tip", V: "abc"}); err != nil {
		t.Fatal(err)
	}
	if g := e.gate(1, s, withRecord); g.kind != gateReady || g.why != "its OK changed while it was read" {
		t.Fatalf("%+v", g)
	}
}

// A finish's change is read in the worker's worktree, and kept with the folder of its workspace that worktree is of.
func TestAFinishsChangeIsReadInTheFolderOfTheWorkspaceThatHoldsIt(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(1)
	own := t.TempDir()
	if r := gitrun.Run(own, "init", "-q", "-b", "main"); r.RC != 0 {
		t.Fatalf("%+v", r)
	}
	teamtest.Set(t, e.home, "gp/worker", "repo", own)
	if _, err := e.d.Exec("UPDATE workspaces SET added_folders = json_array(?) WHERE name = 'gp'", e.repo); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(t.TempDir(), "wt")
	e.git("checkout", "-q", "main")
	e.git("worktree", "add", "-q", wt, "t1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'IDLE', 1, ?)", e.worker, "r1::"+wt)
	if s := e.read(1); s.repo != e.repo || s.found.dir != wt || s.change.ID == "" || s.change.Branch != "t1" || !s.read {
		t.Fatalf("read in %q: %+v", s.repo, s)
	}
}
