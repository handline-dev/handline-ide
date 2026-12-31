package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/gitrun"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out := gitrun.Run(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	if out.RC != 0 {
		t.Fatalf("git %v: %s", args, out.Stderr)
	}
	return strings.TrimSpace(out.Stdout)
}

func commitIn(t *testing.T, dir, name string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", name)
	gitIn(t, dir, "commit", "-q", "-m", name)
	return gitIn(t, dir, "rev-parse", "HEAD")
}

// The branch a handoff carried is set on the runner when it is absent, behind the tip, or where the last bring left it; it is left when it
// holds commits of its own or a worktree has it checked out.
func TestAHandedOffBranchIsSetOnlyWhereItCannotLoseWork(t *testing.T) {
	r := &Runner{}
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	base := commitIn(t, repo, "base")
	tip := commitIn(t, repo, "tip")
	gitIn(t, repo, "checkout", "-q", "-b", "other", base)

	if got := r.setBranch(repo, "work", tip, ""); got != branchSet || revision(repo, "refs/heads/work") != tip {
		t.Fatalf("an absent branch: %q", got)
	}
	gitIn(t, repo, "update-ref", "refs/heads/behind", base)
	if got := r.setBranch(repo, "behind", tip, ""); got != branchSet || revision(repo, "refs/heads/behind") != tip {
		t.Fatalf("a branch behind the tip: %q", got)
	}
	// an amended tip handed on again: the branch still sits where the last bring left it
	amended := commitIn(t, repo, "amended")
	gitIn(t, repo, "update-ref", "refs/heads/again", tip)
	if got := r.setBranch(repo, "again", amended, tip); got != branchSet {
		t.Fatalf("a branch where the last bring left it: %q", got)
	}
	// its own commits: left
	gitIn(t, repo, "checkout", "-q", "-b", "mine", base)
	own := commitIn(t, repo, "mine")
	gitIn(t, repo, "checkout", "-q", "other")
	if got := r.setBranch(repo, "mine", tip, ""); got != branchLeft || revision(repo, "refs/heads/mine") != own {
		t.Fatalf("a branch with commits of its own: %q", got)
	}
	// checked out in a worktree: left
	gitIn(t, repo, "update-ref", "refs/heads/held", base)
	gitIn(t, repo, "worktree", "add", "-q", filepath.Join(t.TempDir(), "wt"), "held")
	if got := r.setBranch(repo, "held", tip, ""); got != branchLeft || revision(repo, "refs/heads/held") != base {
		t.Fatalf("a branch checked out in a worktree: %q", got)
	}
}
