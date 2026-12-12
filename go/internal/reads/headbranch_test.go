package reads

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The branch read from HEAD is the one git names, in a repository and in a linked worktree, and HEAD when it is detached.
func TestHeadBranchIsWhatGitSays(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := t.TempDir()
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=user@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run(repo, "init", "-q", "-b", "main")
	run(repo, "commit", "-q", "--allow-empty", "-m", "first")
	linked := filepath.Join(t.TempDir(), "wt")
	run(repo, "worktree", "add", "-q", "-b", "side/one", linked)
	detached := filepath.Join(t.TempDir(), "d")
	run(repo, "worktree", "add", "-q", "--detach", detached)
	for _, dir := range []string{repo, linked, detached} {
		got, ok := headBranch(dir)
		if want := gitBranch(t, dir); !ok || got != want {
			t.Errorf("%s: read %q %v, git says %q", dir, got, ok, want)
		}
	}
	if _, ok := headBranch(t.TempDir()); ok {
		t.Error("a folder with no repository said a branch")
	}
	if err := os.WriteFile(filepath.Join(linked, ".git"), []byte("not a pointer"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := headBranch(linked); ok {
		t.Error("a .git file that names no git dir said a branch")
	}
}

func gitBranch(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return oneline(string(out))
}
