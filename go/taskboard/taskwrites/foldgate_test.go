package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/taskboard/landok"
)

// foldOn is fold_required set on.
const foldOn = true

func (e *screenEnv) rule(key string, v any) {
	e.t.Helper()
	gp, _, _ := team.WorkspaceID(e.d, "gp")
	if err := team.SetRule(e.d, gp, key, v, "p1", 1); err != nil {
		e.t.Fatal(err)
	}
}

// Where fold_required is kept, a finish to the lander whose later commit rewrites or deletes lines an earlier commit of the task added is
// refused with how to fold; other lines of one file, another task's lines, or the rule off pass.
func TestAFinishWhoseCommitsRedoEachOtherIsRefusedWhereFoldRequired(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 2, "first")
	e.commit(1)
	e.edit("go/a.go", 1, 2, "again")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, "T1 handed to") {
		t.Fatalf("rule off: %q", got)
	}
	e.rule(team.RuleFoldRequired, foldOn)

	e.task(2)
	e.edit("go/a.go", 0, 2, "first")
	e.commit(2)
	earlier := e.git("rev-parse", "HEAD")
	e.edit("go/a.go", 1, 2, "again")
	e.commit(2)
	later := e.git("rev-parse", "HEAD")
	got := e.finish(2, noRecord)
	if !strings.Contains(got, "T2's commits redo each other") || !strings.Contains(got, shortID(later)+" rewrites 1 lines "+shortID(earlier)+" added in go/a.go") ||
		!strings.Contains(got, "git reset --soft") {
		t.Fatalf("a rewrite: %q", got)
	}
	// the same change in another folder of the workspace than the worker's own, its worktree's, is refused as well
	exec(t, e.d, fmt.Sprintf("INSERT INTO agent_state(agent, state, updated, worktree) VALUES(%q, 'IDLE', 1, %q)", e.worker, "r1::"+e.repo))
	own := t.TempDir()
	if r := gitrun.Run(own, "init", "-q", "-b", "main"); r.RC != 0 {
		t.Fatalf("%+v", r)
	}
	teamtest.Set(t, e.home, "gp/worker", "repo", own)
	if _, err := e.d.Exec("UPDATE workspaces SET added_folders = json_array(?) WHERE name = 'gp'", e.repo); err != nil {
		t.Fatal(err)
	}
	if again := e.finish(2, noRecord); !strings.Contains(again, "T2's commits redo each other") {
		t.Fatalf("a rewrite in another folder: %q", again)
	}
	teamtest.Set(t, e.home, "gp/worker", "repo", e.repo)
	if _, err := e.d.Exec("UPDATE workspaces SET added_folders = '[]' WHERE name = 'gp'"); err != nil {
		t.Fatal(err)
	}

	e.task(3)
	e.write("go/b.go", 3)
	e.commit(3)
	e.git("rm", "-q", "go/b.go")
	e.edit("go/a.go", 3, 4, "instead")
	e.commit(3)
	if got := e.finish(3, noRecord); !strings.Contains(got, "rewrites 3 lines") || !strings.Contains(got, "added in go/b.go") {
		t.Fatalf("a delete: %q", got)
	}

	e.task(4)
	e.edit("go/a.go", 0, 1, "top")
	e.commit(4)
	e.edit("go/a.go", 4, 5, "bottom")
	e.commit(4)
	if got := e.finish(4, noRecord); !strings.HasPrefix(got, "T4 handed to") {
		t.Fatalf("other lines of one file: %q", got)
	}

	e.task(5)
	e.task(6)
	e.edit("go/a.go", 0, 1, "five")
	e.git("commit", "-q", "-m", "part")
	e.recordHead(5)
	e.edit("go/a.go", 0, 1, "six")
	e.commit(6)
	if got := e.finish(6, noRecord); !strings.HasPrefix(got, "T6 handed to") {
		t.Fatalf("another task's lines: %q", got)
	}
}

// The founder's OK is kept by the change's content, so folding an OK'd two-commit change into one commit of the same content keeps it: the
// handoff says the OK holds and the push passes the land check, fold_required and the land gate both kept.
func TestAFoldKeepsTheFoundersOK(t *testing.T) {
	e := newScreenEnv(t)
	e.rule(team.RuleFoldRequired, foldOn)
	e.rule(team.RuleLandCheck, landok.Command)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	e.edit("apps/web/src/a.tsx", 50, 52, "label")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("%q", got)
	}
	if got := errText(e.as("", "task.ok", `"task":1,`)); got != "" {
		t.Fatal(got)
	}
	e.back(1)
	e.git("reset", "-q", "--soft", "main")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, "T1's change already has the owner's OK") {
		t.Fatalf("the folded change: %q", got)
	}
	if ok, why, err := landok.Check(e.d, e.home, e.worker, e.git("rev-parse", "HEAD")); err != nil || !ok || why != "" {
		t.Fatalf("land check of the fold: %v %q, %v", ok, why, err)
	}
}

// A commit of another task among a task's commits, made in the same second (one email for every agent of a clone gives the two one author
// key), is not the task's: the task's later commit rewriting its lines is no redo.
func TestAFinishTellsAnotherTasksCommitOfTheSameSecondApart(t *testing.T) {
	e := newScreenEnv(t)
	e.rule(team.RuleFoldRequired, foldOn)
	const at = "--date=2026-01-01T10:00:00Z"
	e.task(7)
	e.task(8)
	e.git("checkout", "-q", "t7")
	e.edit("go/a.go", 0, 1, "seven")
	e.git("commit", "-q", "-m", "part (T7)", at)
	e.edit("go/a.go", 2, 3, "eight")
	e.git("commit", "-q", "-m", "part of eight", at)
	e.recordHead(8)
	e.edit("go/a.go", 2, 3, "seven again")
	e.git("commit", "-q", "-m", "more (T7)", at)
	if got := e.finish(7, noRecord); !strings.HasPrefix(got, "T7 handed to") {
		t.Fatalf("another task's commit of the same second: %q", got)
	}
}
