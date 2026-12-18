package clustertest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/internal/runner"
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
