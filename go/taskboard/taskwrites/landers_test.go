package taskwrites

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
)

// With two landers named, a finish handed to either reaches the one whose folder holds the repository of the change, and its Ready
// records that lander.
func TestAFinishGoesToTheLanderOfItsRepository(t *testing.T) {
	e := newScreenEnv(t)
	other := t.TempDir()
	teamtest.Seed(t, e.home, "gp/lander2")
	lander2 := teamtest.Key(t, e.home, "gp/lander2")
	teamtest.Set(t, e.home, "gp/lander", "folder", e.repo)
	teamtest.Set(t, e.home, "gp/lander2", "folder", other)
	if _, err := e.d.Exec("UPDATE workspaces SET added_folders = ? WHERE name = 'gp'", fmt.Sprintf("[%q]", other)); err != nil {
		t.Fatal(err)
	}
	e.rule(team.RuleLandBy, e.lander+","+lander2)
	run := func(dir string, args ...string) {
		t.Helper()
		if r := gitrun.Run(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...); r.RC != 0 {
			t.Fatalf("git %v: %s", args, r.Stderr)
		}
	}
	run(other, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(other, "s.go"), []byte("package s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(other, "add", "s.go")
	run(other, "commit", "-q", "-m", "seed")
	run(other, "checkout", "-q", "-b", "t7")
	if err := os.WriteFile(filepath.Join(other, "s.go"), []byte("package s\n// more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(other, "commit", "-q", "-am", "server part (T7)")
	exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'server', %q, 'gp', 1)", e.worker))

	// The worker hands the server change to "the lander": it reaches the lander of the server's repository.
	r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":7,"to":%q,"note":"built it","branch":"t7",`, e.lander))
	if got := errText(r); got != "" {
		t.Fatal(got)
	}
	if e.holder(7) != lander2 {
		t.Fatalf("the server change is held by %s, want %s", e.holder(7), lander2)
	}

	// A change of the main repository handed to the other lander goes to its own.
	e.task(8)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(8)
	r = e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":8,"to":%q,"note":"built it","branch":"t8",`, lander2))
	if got := errText(r); got != "" {
		t.Fatal(got)
	}
	if e.holder(8) != e.lander {
		t.Fatalf("the main repository's change is held by %s, want %s", e.holder(8), e.lander)
	}
}

func TestLanderForPicksTheRepositorysLander(t *testing.T) {
	e := newScreenEnv(t)
	other := t.TempDir()
	teamtest.Seed(t, e.home, "gp/lander2")
	lander2 := teamtest.Key(t, e.home, "gp/lander2")
	teamtest.Set(t, e.home, "gp/lander", "folder", e.repo)
	teamtest.Set(t, e.home, "gp/lander2", "folder", other)
	if r := gitrun.Run(other, "init", "-q", "-b", "main"); r.RC != 0 {
		t.Fatal(r.Stderr)
	}
	ro := team.NewRosterOn(e.d, e.home)
	both := e.lander + "," + lander2
	for _, c := range []struct{ value, repo, want string }{
		{e.lander, other, ""},
		{both, e.repo, e.lander},
		{both, other, lander2},
		{both, t.TempDir(), ""},
		{both, "", ""},
		{"", e.repo, ""},
	} {
		if got := ro.LanderFor(c.value, c.repo); got != c.want {
			t.Errorf("LanderFor(%q, %q) = %q, want %q", strings.ReplaceAll(c.value, e.lander, "L"), c.repo, got, c.want)
		}
	}
}
