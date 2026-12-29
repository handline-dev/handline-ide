package daemon

import (
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/worktreelock"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A commit an agent makes in its worktree of a project on a runner is noted by the runner for the main computer to copy, and pushed to no
// remote: the runner's hook calls hl from the agent's session, which the runner proves the agent's.
// How a test types into and reads a runner's terminal.
const (
	pressEnter = true
	unstyled   = false
)

func TestACommitInAnAgentsWorktreeOnARunnerIsNotPushed(t *testing.T) {
	master, node, home, _ := masterAndRunner(t)
	rn, _ := master.nodes.Runner(node)
	dir := t.TempDir()
	bare := filepath.Join(dir, "o.git")
	for _, args := range [][]string{{"init", "-q", "--bare", "-b", "main", bare}, {"clone", "-q", bare, filepath.Join(dir, "src")},
		{"-C", filepath.Join(dir, "src"), "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first"},
		{"-C", filepath.Join(dir, "src"), "push", "-q", "origin", "HEAD:main"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}

	repo, wt := filepath.Join(dir, "project"), filepath.Join(home, "wt")
	for _, args := range [][]string{{"clone", "-q", bare, repo}, {"-C", repo, "worktree", "add", "-q", "-b", "bob", wt, "origin/main"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	handle, err := rn.Open("bob", wt, "cd "+wt)
	if err != nil {
		t.Fatal(err)
	}
	if err := rn.Keys(handle, "git -c user.name=t -c user.email=t@t commit -q --allow-empty -m work && git rev-parse HEAD > ../made", pressEnter); err != nil {
		t.Fatal(err)
	}
	var made string
	for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
		b, _ := os.ReadFile(filepath.Join(home, "made"))
		made = strings.TrimSpace(string(b))
		state, _ := os.ReadFile(runner.StateFile(home))
		if made != "" && strings.Contains(string(state), `"committed":"`+made+`"`) {
			break
		}
		if time.Now().After(end) {
			rows, _ := rn.Screen(handle, 40, unstyled)
			t.Fatalf("the runner never noted the commit %q: %q", made, rows)
		}
	}
	if out, _ := exec.Command("git", "-C", bare, "rev-parse", "--verify", "--quiet", "refs/heads/bob").Output(); len(out) != 0 {
		t.Fatalf("the commit was pushed: %s", out)
	}
}

// hl use on a runner: the runner holds the command's lease for it, the command gets its port, and the lease is given back when the
// command ends, by hl use, or by the runner once hl use itself is gone.
func TestHlUseOnARunnerHoldsTheLeaseForTheCommand(t *testing.T) {
	master, node, home, hl := masterAndRunner(t)
	rn, _ := master.nodes.Runner(node)
	handle, err := rn.Open("bob", home, "cd "+home+"; export HANDLINE_AGENT=bob")
	if err != nil {
		t.Fatal(err)
	}
	held := func() bool {
		for _, p := range master.leases.View() {
			if len(p.Held) > 0 {
				return true
			}
		}
		return false
	}
	screen := func(want string) {
		t.Helper()
		for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
			rows, err := rn.Screen(handle, 40, unstyled)
			if err == nil && strings.Contains(strings.Join(rows, "\n"), want) {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("the screen never showed %q: %q %v", want, rows, err)
			}
		}
	}
	if err := rn.Keys(handle, hl+` use port -- sh -c 'echo "port-$HL_PORT"'; echo used-$?-$((1+1))`, pressEnter); err != nil {
		t.Fatal(err)
	}
	screen("used-0-2")
	if rows, _ := rn.Screen(handle, 40, unstyled); !regexp.MustCompile(`port-[0-9]+`).MatchString(strings.Join(rows, "\n")) {
		t.Fatalf("the command had no port: %q", rows)
	}
	if held() {
		t.Fatal("hl use did not give the lease back when the command ended")
	}

	if err := rn.Keys(handle, hl+` use port -- sh -c 'echo "taken-$((2+2))"; sleep 60' & echo started-$((5+5))`, pressEnter); err != nil {
		t.Fatal(err)
	}
	screen("taken-4")
	if !held() {
		rows, _ := rn.Screen(handle, 40, unstyled)
		t.Fatalf("no lease is held for the running command: %q", rows)
	}
	if err := rn.Keys(handle, `kill -9 %1; echo killed-$((3+3))`, pressEnter); err != nil {
		t.Fatal(err)
	}
	screen("killed-6")
	for end := time.Now().Add(hangWait); held(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the runner did not give back the lease of a command whose hl use was killed")
		}
	}
}

// A project on a runner has its agent's worktree made there from its own folder, through the link: the master's disk is not touched,
// and a runner offline says so by name.
func TestAWorktreeOfAProjectOnARunnerIsMadeThere(t *testing.T) {
	master, node, home, _, run := masterWithRunner(t, nil)
	repo := filepath.Join(home, "project")
	for _, args := range [][]string{{"init", "-q", "-b", "main", repo},
		{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if _, err := master.db.Exec("UPDATE workspaces SET machine = ?, folder = ?", node, repo); err != nil {
		t.Fatal(err)
	}
	bob := teamtest.Key(t, master.cfg.Home, "bob")
	pool := &worktreepool.Pool{DB: master.db, Disk: master.nodes.DiskOf, Branch: func(string) string { return "bob-work" },
		Base: func(g gitrun.Git, repo, _ string) (string, string, error) {
			return lifecycle.PickBase(g, repo, gitrun.DefaultBranchOn(g, repo))
		}}
	got, why, err := pool.TakeFrom(bob, repo, "")
	if err != nil || why != "" || got.How != "new" || got.Branch != "bob-work" {
		t.Fatalf("%+v %q %v", got, why, err)
	}
	if !strings.HasPrefix(got.Path, worktreelock.Real(repo)+".worktrees.noindex/") {
		t.Fatalf("made at %s", got.Path)
	}
	if out, err := exec.Command("git", "-C", got.Path, "branch", "--show-current").Output(); err != nil || strings.TrimSpace(string(out)) != "bob-work" {
		t.Fatalf("the worktree there: %q %v", out, err)
	}
	if _, err := master.db.Exec("UPDATE devices SET name = 'Mac mini' WHERE id = (SELECT device FROM nodes WHERE id = ?)", node); err != nil {
		t.Fatal(err)
	}
	run.Close()
	for end := time.Now().Add(hangWait); master.nodes.IsLinked(node); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the runner's link did not end")
		}
	}
	if _, why, _ := pool.TakeFrom(bob, repo, ""); why != (hold.Reason{Kind: hold.DeviceOffline, Name: "Mac mini", Cause: "it is not answering: reopen Handline on it"}).Text() {
		t.Fatalf("not answering: %q", why)
	}
}

// The master reads a project on a runner there, its worktrees too, and its own folders here; with the runner gone a read says so by name.
func TestAProjectOnARunnerIsReadThere(t *testing.T) {
	master, node, home, _, run := masterWithRunner(t, nil)
	repo, own := filepath.Join(home, "project"), filepath.Join(home, "own")
	for _, dir := range []string{repo, own} {
		for _, args := range [][]string{{"init", "-q", "-b", "main", dir},
			{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first"},
			{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "work (T7)"}} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v: %s", args, err, out)
			}
		}
	}
	if _, err := master.db.Exec("UPDATE workspaces SET machine = ?, folder = ?", node, repo); err != nil {
		t.Fatal(err)
	}
	if _, err := master.db.Exec("UPDATE devices SET name = 'Mac mini' WHERE id = (SELECT device FROM nodes WHERE id = ?)", node); err != nil {
		t.Fatal(err)
	}
	wt := repo + ".worktrees.noindex/bob"
	for end := time.Now().Add(hangWait); !gitrun.Elsewhere(repo); time.Sleep(100 * time.Millisecond) { // the master reads its workspaces' folders every few seconds
		if time.Now().After(end) {
			t.Fatal("the project is never read on the runner")
		}
	}
	if !gitrun.Elsewhere(repo) || !gitrun.Elsewhere(wt) || gitrun.Elsewhere(own) || gitrun.Elsewhere(repo+"-other") {
		t.Fatal("the project and its worktrees are on the runner; the master's own folder is here")
	}
	if !gitrun.IsDir(repo) || gitrun.Run(repo, "rev-parse", "HEAD").RC != 0 {
		t.Fatal("the project is read over the link")
	}
	tree, err := fileon.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("x\n", fileon.Chunk) // two pieces over the link
	if err := tree.Replace("notes.md", []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, info, err := tree.Read("notes.md", int64(len(body))); err != nil || string(b) != body || info.Size != int64(len(body)) {
		t.Fatalf("its file read over the link: %d bytes %v", len(b), err)
	}
	if infos, err := tree.LstatAll([]string{"notes.md", "missing"}); err != nil || infos[0] == nil || infos[1] != nil {
		t.Fatalf("its files' facts: %v %v", infos, err)
	}
	tree.Close()

	run.Close()
	for end := time.Now().Add(hangWait); master.nodes.IsLinked(node); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the runner's link did not end")
		}
	}
	if r := gitrun.Run(repo, "rev-parse", "HEAD"); r.RC != -1 || r.Stderr != "Mac mini is offline" {
		t.Fatalf("offline: %+v", r)
	}
	if _, err := gitrun.Unlanded(repo, "HEAD"); err == nil || err.Error() != "Mac mini is offline" {
		t.Fatalf("a change read there: %v", err)
	}
	if _, err := fileon.Open(repo); err == nil || err.Error() != "Mac mini is offline" {
		t.Fatalf("its files offline: %v", err)
	}
	if gitrun.IsDir(repo) || gitrun.Run(own, "rev-parse", "HEAD").RC != 0 {
		t.Fatal("the runner's folder is not read here; the master's own still is")
	}
}
