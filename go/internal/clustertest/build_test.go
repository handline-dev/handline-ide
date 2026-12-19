package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
)

// logSays is whether n's log has s.
func logSays(n *cluster.Node, s string) bool {
	b, _ := os.ReadFile(n.Log())
	return strings.Contains(string(b), s)
}

// logSize is how long n's log is now.
func logSize(n *cluster.Node) int64 {
	fi, _ := os.Stat(n.Log())
	if fi == nil {
		return 0
	}
	return fi.Size()
}

// linkedAgain is whether n's log, past from, shows its daemon starting again and then linking. Taking a build starts again by exec,
// which keeps the pid, so the executable changes before the new build writes the hooks.
func linkedAgain(n *cluster.Node, from int64) bool {
	b, _ := os.ReadFile(n.Log())
	if int64(len(b)) < from {
		return false
	}
	s := string(b[from:])
	i := strings.LastIndex(s, "handlined: starting again as what this machine is now")
	return i >= 0 && strings.Contains(s[i:], "runner: linked to the main computer at")
}

// runsOn is whether n's daemon runs the executable at path.
func runsOn(n *cluster.Node, path string) bool {
	a, errA := os.Stat(n.Exe())
	b, errB := os.Stat(path)
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// A runner on another build than the master's takes the master's build by itself and starts again on it; started again on its old
// build, it starts on the kept one.
func TestALentMacRunsTheMastersBuild(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	r := c.Runners[0]
	kept := filepath.Join(runner.BuildDir(r.Home), "handlined")
	r.RunOn(BuildAs(t, "older1"))
	from := logSize(r)
	if err := r.Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the runner on the master's build", func() bool { return runsOn(r, kept) && linkedAgain(r, from) })
	if b, _ := os.ReadFile(filepath.Join(runner.HooksDir(r.Home), "pre-push")); !strings.Contains(string(b), filepath.Join(runner.BuildDir(r.Home), "hl")) {
		t.Fatalf("its hooks call another hl: %s", b)
	}
	if err := r.Restart(); err != nil { // the app starts it on its own, older build
		t.Fatal(err)
	}
	waitFor(t, "the runner started on the kept build", func() bool { return runsOn(r, kept) })
}

// A runner on another build than the master's whose wire meets the master's takes new sessions, and while a turn runs there it stays
// on its own build instead of starting again on the master's, and its Mac app is told the master's release without installing it.
func TestARunnerOnAnotherBuildTakesWorkWhileItsWireMeetsTheMasters(t *testing.T) {
	t.Parallel()
	c, q, root, folder := chatRowsCluster(t)
	r := c.Runners[0]
	node := joined.NodeIDOf(r.Home)
	start := func(name string) {
		t.Helper()
		opened := func() bool { _, err := os.Stat(filepath.Join(root, name+".jsonl")); return err == nil }
		for i, end := 0, time.Now().Add(MoveWait); !opened(); i++ { // again until a heartbeat has named the runner's login
			if time.Now().After(end) {
				t.Fatalf("%s did not start on the runner", name)
			}
			_, err := c.Master.Call("session.start", map[string]any{"agent": name, "repo": folder, "request_id": fmt.Sprint("start-", name, i)})
			t.Logf("%s's start: %v", name, err)
			time.Sleep(PollEvery)
		}
	}
	start("chatty") // its turn runs until its input ends
	waitFor(t, "chatty's turn", func() bool {
		var n int
		return q.QueryRow("SELECT COUNT(*) FROM hook_applied WHERE agent = 'a90'").Scan(&n) == nil && n > 0
	})
	if err := os.WriteFile(runner.AppFile(r.Home), []byte(`{"version":"0.8.0","channel":"stable"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	from := logSize(r)
	c.Master.RunOn(BuildAs(t, "0.9.0+newer1"))
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the runner linked to the master on another build", func() bool {
		return strings.Contains(logPast(r, from), "runner: linked to the main computer at")
	})
	start("typist")
	var on string
	if err := q.QueryRow("SELECT node FROM node_sessions WHERE agent = 'a91'").Scan(&on); err != nil || on != node {
		t.Fatalf("typist's session is on %q, not the runner's %q: %v", on, node, err)
	}
	if !runsOn(r, filepath.Join(Build(t), "handlined")) || logSays(r, "taking its build") {
		t.Fatal("the runner took the master's build while a turn ran there")
	}
	var told []byte
	waitFor(t, "the app told the master's release", func() bool {
		told, _ = os.ReadFile(runner.AppUpdateFile(r.Home))
		return len(told) > 0
	})
	if string(told) != `{"version":"0.9.0"}` {
		t.Fatalf("while a turn runs the app is told %s", told)
	}
}
