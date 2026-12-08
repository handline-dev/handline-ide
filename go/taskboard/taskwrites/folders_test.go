package taskwrites

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
)

// townFix is a screen fix of task id to apps/web/src/town/c.tsx, a folder no approved task of the worker touched, read for its finish.
func (e *screenEnv) townFix(id int) screenRead {
	e.t.Helper()
	e.git("checkout", "-q", "main")
	e.task(id)
	e.edit("apps/web/src/town/c.tsx", 0, 2, fmt.Sprintf("fix %d", id))
	e.commit(id)
	return e.read(id)
}

// approved records task id Ready by `by` and given an OK by `judge`, its commit touching apps/web/src/town landed on main.
func (e *screenEnv) approved(id int, by, judge string) {
	e.t.Helper()
	e.git("checkout", "-q", "main")
	e.edit("apps/web/src/town/c.tsx", 10, 11, fmt.Sprintf("work %d", id))
	e.commit(id)
	if err := db.AddReady(e.d, int64(id), by, e.lander, 0); err != nil {
		e.t.Fatal(err)
	}
	if err := db.AddVerdict(e.d, int64(id), judge, db.VerdictOK, 0); err != nil {
		e.t.Fatal(err)
	}
}

// A screen fix in a folder the worker's approved work touched takes its automatic OK; one in a folder new to it is Ready for the founder
// with the folder named; with screen_fix_known_folders off, the folder does not matter.
func TestAScreenFixInAFolderNewToTheAgentIsReady(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "fix")
	e.commit(1)
	if g := e.gate(1, e.read(1), withRecord); g.kind != gateAuto {
		t.Fatalf("a known folder: %+v", g)
	}
	s := e.townFix(2)
	if !s.fix {
		t.Fatalf("not a fix: %+v", s)
	}
	want := "a folder new to <@" + e.worker + ">: apps/web/src/town"
	if g := e.gate(2, s, withRecord); g.kind != gateReady || g.why != want {
		t.Fatalf("a new folder: %+v", g)
	}
	const anyFolder = false
	teamtest.Set(t, e.home, "gp/worker", team.ScreenFixKnownFoldersKey, anyFolder)
	if g := e.gate(2, e.read(2), withRecord); g.kind != gateAuto {
		t.Fatalf("the setting off: %+v", g)
	}
}

// What makes a folder known: a person's OK of a task the worker or a temp of it finished. An automatic OK adds nothing, nor does the
// judged task's own work, nor a Ready made after the OK.
func TestOnlyAPersonsOKOfTheAgentsWorkMakesAFolderKnown(t *testing.T) {
	e := newScreenEnv(t)
	e.approved(5, e.worker, db.AutoVerdictBy)
	if g := e.gate(6, e.townFix(6), withRecord); g.kind != gateReady {
		t.Fatalf("an automatic OK made the folder known: %+v", g)
	}
	e.approved(7, e.lander, "p1")
	if err := db.AddReady(e.d, 7, e.worker, e.lander, 0); err != nil {
		t.Fatal(err)
	}
	if g := e.gate(8, e.townFix(8), withRecord); g.kind != gateReady {
		t.Fatalf("another agent's approved work, or a Ready after its OK, made the folder known: %+v", g)
	}

	e.approved(9, e.worker, "p1")
	town := []gitrun.ChangedFile{{Path: "apps/web/src/town/c.tsx"}}
	if got, err := newFolders(e.d, e.repo, e.worker, 9, town, nil); err != nil || len(got) != 1 {
		t.Fatalf("the judged task's own work counted: %v %v", got, err)
	}
	if g := e.gate(10, e.townFix(10), withRecord); g.kind != gateAuto {
		t.Fatalf("the worker's approved work: %+v", g)
	}
	if got, _ := newFolders(e.d, e.repo, e.worker, 10, []gitrun.ChangedFile{{Path: "apps/web/test/town/c.test.tsx"}}, nil); strings.Join(got, ",") != "apps/web/test/town" {
		t.Fatalf("a test file in a new folder: %v", got)
	}
	if got, _ := newFolders(e.d, e.repo, e.worker, 10, []gitrun.ChangedFile{{Path: "apps/web/src/town/inner/d.tsx"}}, nil); len(got) != 1 {
		t.Fatalf("a subfolder of a known folder: %v", got)
	}
}

// A temp's approved task counts for the agent it was hired from.
func TestATempsApprovedWorkCountsForItsAgent(t *testing.T) {
	e := newScreenEnv(t)
	exec(t, e.d, fmt.Sprintf(`INSERT INTO agents(workspace, name, owner, created_at, hired_from)
		SELECT workspace, 'worker-2', owner, 1, %q FROM agents WHERE name = 'worker'`, e.worker))
	temp := teamtest.Key(t, e.home, "gp/worker-2")
	e.approved(5, temp, "p1")
	if g := e.gate(6, e.townFix(6), withRecord); g.kind != gateAuto {
		t.Fatalf("%+v", g)
	}
}

// A record that cannot be read leaves the fix Ready for the founder.
func TestAnUnreadableRecordIsReady(t *testing.T) {
	e := newScreenEnv(t)
	s := e.townFix(2)
	s.unknown = unknownFolders(e.d, filepath.Join(e.repo, "gone"), e.worker, 2, s.change.Files, nil)
	if !strings.Contains(s.unknown, "could not be read") {
		t.Fatalf("%q", s.unknown)
	}
	if g := e.gate(2, s, withRecord); g.kind != gateReady {
		t.Fatalf("%+v", g)
	}
}

// Only landed commits count: a commit on another branch whose subject names a task a person OK'd makes no folder known.
func TestACommitOffMainNamingAnApprovedTaskCountsForNothing(t *testing.T) {
	e := newScreenEnv(t)
	e.git("checkout", "-q", "-b", "launder", "main")
	e.edit("apps/web/src/town/c.tsx", 5, 6, "launder")
	const fixTask = 11
	e.git("commit", "-q", "-m", fmt.Sprintf("launder (T%d, T%d)", knownTask, fixTask))
	town := []gitrun.ChangedFile{{Path: "apps/web/src/town/c.tsx"}}
	if got, err := newFolders(e.d, e.repo, e.worker, fixTask, town, nil); err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	files, err := gitrun.FilesOfTasks(e.repo, []int64{knownTask, fixTask})
	if err != nil || len(files[fixTask]) != 0 || !slices.Contains(files[knownTask], "apps/web/src/a.tsx") {
		t.Fatalf("%v %v", files, err)
	}
}

// The folders of the judged task's own OK'd change count when a person gave that OK, not when it was automatic.
func TestTheJudgedTasksOwnOKCountsOnlyFromAPerson(t *testing.T) {
	for _, c := range []struct {
		judge string
		known bool
	}{{db.AutoVerdictBy, false}, {"p1", true}} {
		e := newScreenEnv(t)
		s := e.townFix(12)
		if err := db.AddReady(e.d, 12, e.worker, e.lander, 0, changeFields(s.change.ID, s.change.Tip)...); err != nil {
			t.Fatal(err)
		}
		if err := db.AddVerdict(e.d, 12, c.judge, db.VerdictOK, 0, changeFields(s.change.ID, s.change.Tip)...); err != nil {
			t.Fatal(err)
		}
		e.edit("apps/web/src/town/c.tsx", 3, 4, "more")
		e.commit(12)
		if s := e.read(12); !s.fix || (s.unknown == "") != c.known {
			t.Fatalf("an OK by %s: %+v", c.judge, s)
		}
	}
}
