package daemon

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workcopy"
)

// A real runner finishes from its copied claim even when its branch was never pushed.
func TestRunnerFinishUsesCopiedClaimWithoutPush(t *testing.T) {
	master, node, home, hl, _ := masterWithRunner(t, nil)
	root := t.TempDir()
	remote, main, theirs, worktree := filepath.Join(root, "remote.git"), filepath.Join(root, "main"), filepath.Join(root, "runner"), filepath.Join(home, "work")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "--bare", "-b", "main", remote)
	git("clone", "-q", remote, main)
	git("-C", main, "config", "user.name", "test")
	git("-C", main, "config", "user.email", "test@example.com")
	git("-C", main, "commit", "-q", "--allow-empty", "-m", "base")
	git("-C", main, "push", "-q", "origin", "HEAD:main")
	git("clone", "-q", remote, theirs)
	git("-C", theirs, "config", "user.name", "test")
	git("-C", theirs, "config", "user.email", "test@example.com")
	git("-C", theirs, "worktree", "add", "-q", "-b", "runner-work", worktree)
	git("-C", worktree, "commit", "-q", "--allow-empty", "-m", "work")
	sha := git("-C", worktree, "rev-parse", "HEAD")
	git("-C", theirs, "remote", "set-url", "--push", "origin", filepath.Join(root, "no-push"))
	teamtest.Set(t, master.cfg.Home, "bob", "repo", main)
	bob := teamtest.Key(t, master.cfg.Home, "bob")
	if _, err := master.db.Exec("UPDATE workspaces SET machine = ? WHERE name = 'bob'", master.nodes.Self); err != nil {
		t.Fatal(err)
	}
	folders, _ := json.Marshal(map[string]string{main: theirs})
	if _, err := master.db.Exec("INSERT INTO workspace_copies(workspace, node, folders, copied_at) SELECT id, ?, ?, 1 FROM workspaces WHERE name = 'bob'", node, string(folders)); err != nil {
		t.Fatal(err)
	}
	if _, err := master.db.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, delivered_at, device) VALUES(1, 'work', ?, 'p1', 1, 1, ?)", bob, node); err != nil {
		t.Fatal(err)
	}
	if _, err := master.db.Exec("INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", bob); err != nil {
		t.Fatal(err)
	}
	claim, ref, _, _, err := workrefs.Current(master.db, 1)
	if err != nil {
		t.Fatal(err)
	}
	rn, _ := master.nodes.Runner(node)
	handle, err := rn.Open(bob, worktree, "cd "+worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(master.db, 1, claim, node, bob, theirs, sha); err != nil {
		t.Fatal(err)
	}
	puller := &workcopy.Puller{DB: master.db, Self: master.nodes.Self, Dir: filepath.Join(home, "bundles"), Call: master.nodes.Call}
	row := workrefs.Row{Task: 1, Claim: claim, Ref: ref, ReportedSHA: sha, ReportedNode: node, ReportedAgent: bob, ReportedDir: theirs}
	if err := puller.Pull(row); err != nil {
		t.Fatal(err)
	}
	git("-C", worktree, "switch", "-q", "-c", "new-name")
	if err := rn.Keys(handle, hl+" task done "+"T"+"1 finished; echo finish-status-$?", pressEnter); err != nil {
		t.Fatal(err)
	}
	retried := false
	for end := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
		rows, err := rn.Screen(handle, 40, unstyled)
		text := strings.Join(rows, "\n")
		if err == nil && !retried && strings.Contains(text, "now recorded as in your hand") && strings.Contains(text, "finish-status-1") {
			if err := rn.Keys(handle, hl+" task done "+"T"+"1 finished; echo retry-status-$?", pressEnter); err != nil {
				t.Fatal(err)
			}
			retried = true
		}
		if err == nil && retried && strings.Contains(text, "retry-status-0") {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("finish did not succeed: %q %v", rows, err)
		}
	}
	change, err := db.TaskChangeOf(master.db, 1)
	if err != nil || change == nil || change.Branch != "new-name" || change.Tip != sha {
		t.Fatalf("change %+v: %v", change, err)
	}
	if got := git("-C", main, "rev-parse", "refs/heads/new-name"); got != sha {
		t.Fatalf("local branch: %s", got)
	}
	if refs := git("-C", remote, "for-each-ref", "--format=%(refname)"); strings.Contains(refs, "new-name") || strings.Contains(refs, "runner-work") {
		t.Fatalf("pushed work: %s", refs)
	}
}
