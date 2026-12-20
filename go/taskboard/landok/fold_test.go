package landok

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// foldOn is fold_required set on.
const foldOn = true

// With fold_required kept and no land gate, a push in which a task's later commit deletes a file its earlier commit added is refused,
// one line per task naming who handed it to the lander; with the rule off it passes unread, and a folded push passes.
func TestCheckRefusesATasksCommitsThatRedoEachOtherWhereFoldRequired(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/lander", "gp/maker")
	e := &repoEnv{t: t, d: d, repo: t.TempDir()}
	e.git("init", "-q", "-b", "main")
	e.write("go/a.go", "package a\n")
	base := e.commit("seed")
	lander, maker := teamtest.Key(t, home, "gp/lander"), teamtest.Key(t, home, "gp/maker")
	teamtest.Set(t, home, "gp/lander", "repo", e.repo)
	if _, err := db.AddEvent(d, maker, "task_handoff", db.KV{K: "task_id", V: 8}, db.KV{K: "from", V: maker}, db.KV{K: "to", V: lander}); err != nil {
		t.Fatal(err)
	}
	e.git("checkout", "-q", "-b", "work")
	e.write("go/b.go", "package a\n\nvar b = 1\n")
	added := e.commit("add b (T8)")
	e.git("rm", "-q", "go/b.go")
	e.write("go/c.go", "package a\n\nvar c = 1\n")
	later := e.commit("move b to c (T8)")
	if ok, why, err := Check(d, home, lander, later); err != nil || !ok || !strings.Contains(why, "no land gate") {
		t.Fatalf("rule off: %v %q, %v", ok, why, err)
	}
	id, _, err := team.WorkspaceID(d, "gp")
	if err != nil {
		t.Fatal(err)
	}
	if err := team.SetRule(d, id, team.RuleFoldRequired, foldOn, "p1", 1); err != nil {
		t.Fatal(err)
	}
	ok, why, err := Check(d, home, lander, later)
	want := "T8: " + short(later) + " rewrites 3 lines " + short(added) + " added in go/b.go: hand T8 back to maker to fold"
	if err != nil || ok || why != want {
		t.Fatalf("Check = %v %q, %v; want %q", ok, why, err, want)
	}
	// pushed from another folder of the lander's workspace than its own, the push is read there
	own := &repoEnv{t: t, d: d, repo: t.TempDir()}
	own.git("init", "-q", "-b", "main")
	own.write("x", "x\n")
	own.commit("own")
	teamtest.Set(t, home, "gp/lander", "repo", own.repo)
	if _, err := d.Exec("UPDATE workspaces SET added_folders = json_array(?) WHERE name = 'gp'", e.repo); err != nil {
		t.Fatal(err)
	}
	if ok, why, err := Check(d, home, lander, later); err != nil || ok || why != want {
		t.Fatalf("from another folder: Check = %v %q, %v; want %q", ok, why, err, want)
	}
	teamtest.Set(t, home, "gp/lander", "repo", e.repo)
	if _, err := d.Exec("UPDATE workspaces SET added_folders = '[]' WHERE name = 'gp'"); err != nil {
		t.Fatal(err)
	}
	e.git("reset", "-q", "--soft", base)
	folded := e.commit("c (T8)")
	if ok, why, err := Check(d, home, lander, folded); err != nil || !ok || why != "no task's commits in it redo each other" {
		t.Fatalf("folded: %v %q, %v", ok, why, err)
	}
}

// A commit of another task made in the same second as a task's commit (every agent of a clone commits under one email, so the two share
// an author key) is not that task's: rewriting its lines is no redo of either task.
func TestCheckTellsTwoTasksCommitsMadeInTheSameSecondApart(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/lander")
	e := &repoEnv{t: t, d: d, repo: t.TempDir()}
	e.git("init", "-q", "-b", "main")
	e.write("go/a.go", "package a\n")
	e.commit("seed")
	lander := teamtest.Key(t, home, "gp/lander")
	teamtest.Set(t, home, "gp/lander", "repo", e.repo)
	id, _, err := team.WorkspaceID(d, "gp")
	if err != nil {
		t.Fatal(err)
	}
	if err := team.SetRule(d, id, team.RuleFoldRequired, foldOn, "p1", 1); err != nil {
		t.Fatal(err)
	}
	e.git("checkout", "-q", "-b", "work")
	e.write("go/b.go", "package a\n\nvar b = 1\n")
	e.commit("add b (T8)")
	e.commits-- // the next commit is made in the same second
	e.write("go/b.go", "package a\n\nvar b = 2\n")
	tip := e.commit("change b (T9)")
	if ok, why, err := Check(d, home, lander, tip); err != nil || !ok || why != "no task's commits in it redo each other" {
		t.Fatalf("Check = %v %q, %v", ok, why, err)
	}
}
