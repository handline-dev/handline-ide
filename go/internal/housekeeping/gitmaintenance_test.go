package housekeeping

import (
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

func TestGitMaintenanceRunsOncePerDeskRepositoryAndNeverOverlaps(t *testing.T) {
	q := storetest.Open(t)
	storetest.Exec(t, q, `INSERT INTO worktree_folders(path, repo) VALUES
		('/first/desk-one', '/first'), ('/first/desk-two', '/first'), ('/second/desk', '/second')`)
	type command struct {
		repo string
		args []string
	}
	calls := make(chan command, 10)
	release := make(chan struct{})
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	sweep := &GitMaintenance{Stop: stop, Log: func(string) {}, git: func(repo string, _ time.Duration, args ...string) gitrun.Result {
		calls <- command{repo, args}
		select {
		case <-release:
		case <-stop:
		}
		return gitrun.Result{}
	}}
	check := func(now int64) {
		t.Helper()
		if err := sweep.Check(q, now); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(repo string) {
		t.Helper()
		select {
		case got := <-calls:
			want := []string{"-c", "maintenance.auto=true", "-c", "gc.auto=6700", "maintenance", "run", "--auto", "--no-detach"}
			if got.repo != repo || !slices.Equal(got.args, want) {
				t.Fatalf("maintenance call %+v, want %s %v", got, repo, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("maintenance did not start in %s", repo)
		}
	}
	check(1)
	first := sweep.done
	expect("/first")
	check(1 + gitMaintenanceEvery)
	if sweep.done != first {
		t.Fatal("started another batch while the first repository was running")
	}
	close(release)
	expect("/second")
	select {
	case <-first:
	case <-time.After(5 * time.Second):
		t.Fatal("maintenance batch did not finish")
	}
	check(gitMaintenanceEvery)
	if sweep.done != first {
		t.Fatal("started another batch before the interval")
	}
	check(1 + gitMaintenanceEvery)
	expect("/first")
	expect("/second")
}

func TestOlderGitKeepsTheMaintenanceGCChildInTheForeground(t *testing.T) {
	var calls [][]string
	sweep := &GitMaintenance{Log: func(string) {}, git: func(_ string, _ time.Duration, args ...string) gitrun.Result {
		calls = append(calls, args)
		if slices.Contains(args, "--no-detach") {
			return gitrun.Result{RC: 129, Stderr: "error: unknown option `no-detach'"}
		}
		return gitrun.Result{}
	}}
	sweep.maintain([]string{"/repo"})
	want := []string{"-c", "maintenance.auto=true", "-c", "gc.auto=6700", "-c", "gc.autoDetach=false", "maintenance", "run", "--auto"}
	if len(calls) != 2 || !slices.Equal(calls[1], want) {
		t.Fatalf("maintenance calls: %v, want retry %v", calls, want)
	}
}
