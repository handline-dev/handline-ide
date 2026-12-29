package compose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/testgit"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

var bringGit = testgit.Run

// A main computer that took over from its copy holds the commits of its tasks only in work-mirror.git: a task that moved to it starts at
// its pin, read from there into the workspace repository; with the commit in neither, the start is refused.
func TestAPromotedMainStartsAMovedTaskAtItsPinFromItsWorkMirror(t *testing.T) {
	home := t.TempDir()
	repo := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	bringGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	bringGit(t, repo, "add", "a")
	bringGit(t, repo, "commit", "-q", "-m", "one")
	// the moved work: a commit the repository never had, held under its claim ref in the mirror
	other := filepath.Join(t.TempDir(), "work")
	bringGit(t, repo, "clone", "-q", repo, other)
	if err := os.WriteFile(filepath.Join(other, "b"), []byte("moved"), 0o644); err != nil {
		t.Fatal(err)
	}
	bringGit(t, other, "add", "b")
	bringGit(t, other, "commit", "-q", "-m", "moved")
	pin := bringGit(t, other, "rev-parse", "HEAD")
	ref := "refs/handline/work/7-0"
	bringGit(t, other, "update-ref", ref, pin)

	db, err := store.Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	pool := &worktreepool.Pool{DB: db, Bring: bringCommit(home, nil),
		Base: func(gitrun.Git, string, string) (string, string, error) { return "main", "main", nil }}

	if _, why, err := pool.TakeAt("bob", repo, worktreepool.PinAt{Ref: ref, SHA: pin}); err != nil || !strings.Contains(why, "is not in") {
		t.Fatalf("no mirror yet: %q %v", why, err)
	}
	if out := gitrun.RunTimeout(home, time.Minute, "init", "--bare", "-q", workbundle.MirrorRepo(home)); out.RC != 0 {
		t.Fatal(out.Stderr)
	}
	bringGit(t, other, "push", "-q", workbundle.MirrorRepo(home), ref+":"+ref)
	got, why, err := pool.TakeAt("bob", repo, worktreepool.PinAt{Ref: ref, SHA: pin})
	if err != nil || why != "" {
		t.Fatalf("with the pin in the mirror: %q %v", why, err)
	}
	if head := bringGit(t, got.Path, "rev-parse", "HEAD"); head != pin {
		t.Fatalf("started at %s, not at the pin %s", head, pin)
	}
}
