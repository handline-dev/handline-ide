package worktreepool

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

// far is another machine: this one's disk, every call recorded.
type far struct {
	Local
	mu     sync.Mutex
	calls  []string
	silent bool // its paths are not answered
}

func (f *far) note(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
}

func (f *far) Git(dir string, limit time.Duration, args ...string) gitrun.Result {
	f.note("git " + strings.Join(args, " "))
	return f.Local.Git(dir, limit, args...)
}
func (f *far) Path(p string) (PathInfo, error) {
	f.note("path")
	if f.silent {
		return PathInfo{}, errors.New("link down")
	}
	return f.Local.Path(p)
}
func (f *far) Real(p string) string    { f.note("real"); return f.Local.Real(p) }
func (f *far) MkdirAll(d string) error { f.note("mkdir"); return f.Local.MkdirAll(d) }
func (f *far) Setup(repo, wt string, s worktreesetup.Setup, now time.Time, limit time.Duration) worktreesetup.Result {
	f.note("setup")
	return f.Local.Setup(repo, wt, s, now, limit)
}

func (f *far) saw(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// A take for an agent whose project is on another machine makes, checks out and sets up its worktree there, with the base read there
// too; a machine that cannot be reached gives no desk and says why.
func TestAProjectOnAnotherMachineHasItsWorktreeMadeThere(t *testing.T) {
	r := newRig(t)
	d := &far{}
	var based gitrun.Git
	r.pool.Base = func(g gitrun.Git, _, _ string) (string, string, error) { based = g; return "main", "local main", nil }
	r.pool.Setup = func(agent, repo, desk string, on Disk) string {
		on.Setup(repo, desk, worktreesetup.Setup{}, time.Now(), time.Second)
		return ""
	}
	r.pool.Disk = func(agent string) (Disk, string) {
		switch agent {
		case "far":
			return d, ""
		case "off":
			return nil, "MacBook Air is offline"
		}
		return nil, ""
	}
	got := r.take("far")
	if got.How != "new" || got.Branch != "far-work" || !here.exists(got.Path) || based != Disk(d) {
		t.Fatalf("%+v, base read on %v", got, based)
	}
	for _, c := range []string{"git worktree add", "git checkout", "mkdir", "setup", "path"} {
		if !d.saw(c) {
			t.Fatalf("%q was not asked of the project's machine: %v", c, d.calls)
		}
	}
	if _, why, err := r.pool.TakeFrom("off", r.repo, ""); why != "MacBook Air is offline" || err != nil {
		t.Fatalf("an unreachable machine: %q %v", why, err)
	}
	n := len(d.calls)
	if r.take("near"); len(d.calls) != n {
		t.Fatal("an agent of this machine's project went to the other machine")
	}
}

// A machine that stops answering mid-take ends the take with the error, and nothing of the project's pool is forgotten or made.
func TestAMachineThatDoesNotAnswerEndsTheTakeAndKeepsThePool(t *testing.T) {
	r := newRig(t)
	d := &far{}
	r.pool.Disk = func(string) (Disk, string) { return d, "" }
	first := r.take("far")
	r.take("other")
	if _, err := r.db.Exec("UPDATE worktree_folders SET holder = NULL WHERE path != ?", first.Path); err != nil {
		t.Fatal(err)
	}
	d.silent = true
	before, _ := List(r.db, "")
	if _, _, err := r.pool.TakeFrom("far", r.repo, ""); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("a take on a silent machine: %v", err)
	}
	if after, _ := List(r.db, ""); len(after) != len(before) {
		t.Fatalf("the pool changed: %v -> %v", before, after)
	}
}
