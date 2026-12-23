package lentrun

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/testfiles"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, body string) {
	t.Helper()
	testfiles.Write(t, filepath.Dir(path), map[string]string{filepath.Base(path): body})
}

func read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "<none>"
	}
	return string(b)
}

// repo is a worktree with one commit, which ignores ignored/; its identity is the repo's own, as an agent's clone has one.
func repo(t *testing.T) string {
	t.Helper()
	top, _ := filepath.EvalSymlinks(t.TempDir())
	run(t, top, "init", "-q", "-b", "main")
	run(t, top, "config", "user.name", "Test")
	run(t, top, "config", "user.email", "test@example.invalid")
	write(t, filepath.Join(top, "a.txt"), "a\n")
	write(t, filepath.Join(top, ".gitignore"), "ignored/\n")
	run(t, top, "add", "-A")
	run(t, top, "commit", "-q", "-m", "first")
	return top
}

// A worktree with a change and an untracked file is sent as one commit on HEAD, its ignored files left out and its index untouched;
// the clone checks out exactly that commit, and the next bundle carries only what the clone lacks.
func TestASnapshotGoesOverABundleAndTheNextBundleSendsOnlyWhatIsNew(t *testing.T) {
	top := repo(t)
	head := run(t, top, "rev-parse", "HEAD")
	if sha, _, err := Snapshot(top); err != nil || sha != head {
		t.Fatalf("a clean worktree: %q %v; want HEAD %s", sha, err, head)
	}
	write(t, filepath.Join(top, "a.txt"), "changed\n")
	write(t, filepath.Join(top, "b.txt"), "new\n")
	write(t, filepath.Join(top, "ignored", "x"), "cache\n")
	status := run(t, top, "status", "--porcelain")
	sha, _, err := Snapshot(top)
	if err != nil || sha == head {
		t.Fatalf("snapshot %q %v", sha, err)
	}
	if got := run(t, top, "rev-parse", sha+"^"); got != head {
		t.Fatalf("parent %s; want HEAD %s", got, head)
	}
	if now := run(t, top, "status", "--porcelain"); now != status {
		t.Fatalf("status was %q, now %q: the snapshot touched the index", status, now)
	}

	clone := filepath.Join(t.TempDir(), "clone")
	if err := Clone(clone); err != nil {
		t.Fatal(err)
	}
	have, err := Have(clone)
	if err != nil || len(have) != 0 {
		t.Fatalf("a new clone has %v %v", have, err)
	}
	full := filepath.Join(t.TempDir(), "full.bundle")
	if sent, err := Bundle(top, []string{sha}, have, full); err != nil || !sent {
		t.Fatalf("bundle: %v %v", sent, err)
	}
	if err := Fetch(clone, full); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(clone, "left.txt"), "from a run before\n")
	if err := Checkout(clone, sha); err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(clone, "a.txt")) != "changed\n" || read(filepath.Join(clone, "b.txt")) != "new\n" {
		t.Fatal("the clone is not at the snapshot")
	}
	if read(filepath.Join(clone, "ignored", "x")) != "<none>" || read(filepath.Join(clone, "left.txt")) != "<none>" {
		t.Fatal("an ignored file was sent, or an untracked file was left")
	}
	if have, _ = Have(clone); len(have) != 1 || have[0] != sha {
		t.Fatalf("have %v; want %s", have, sha)
	}
	if sent, err := Bundle(top, []string{sha}, have, filepath.Join(t.TempDir(), "same.bundle")); err != nil || sent {
		t.Fatalf("a commit the clone has: sent %v %v", sent, err)
	}
	if refs := run(t, top, "for-each-ref", Ref); refs != "" {
		t.Fatalf("the main repo keeps %q", refs)
	}
	nextBundle(t, top, clone, have)
}

// nextBundle sends the clone holding have a new change of top: only what it lacks goes, and it checks the change out.
func nextBundle(t *testing.T, top, clone string, have []string) {
	write(t, filepath.Join(top, "c.txt"), "next\n")
	next, _, err := Snapshot(top)
	if err != nil {
		t.Fatal(err)
	}
	small := filepath.Join(t.TempDir(), "next.bundle")
	if sent, err := Bundle(top, []string{next}, have, small); err != nil || !sent {
		t.Fatalf("next bundle: %v %v", sent, err)
	}
	if prereq := run(t, top, "bundle", "list-heads", small); !strings.Contains(prereq, next) {
		t.Fatalf("heads %q", prereq)
	}
	if verify := run(t, clone, "bundle", "verify", small); !strings.Contains(verify, "requires") {
		t.Fatalf("the next bundle carries the whole history: %q", verify)
	}
	if err := Fetch(clone, small); err != nil {
		t.Fatal(err)
	}
	if err := Checkout(clone, next); err != nil || read(filepath.Join(clone, "c.txt")) != "next\n" {
		t.Fatalf("checkout next: %v", err)
	}
}

// What a run changes, adds or removes in files git does not ignore comes back to the worktree; an ignored file it writes, or what was
// there before the mark (an install), does not.
func TestWhatARunChangesComesBackAndIgnoredFilesStay(t *testing.T) {
	top := repo(t)
	write(t, filepath.Join(top, "b.txt"), "b\n")
	sha, _, err := Snapshot(top)
	if err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	bundle := filepath.Join(t.TempDir(), "b.bundle")
	if err := Clone(clone); err != nil {
		t.Fatal(err)
	}
	if _, err := Bundle(top, []string{sha}, nil, bundle); err != nil {
		t.Fatal(err)
	}
	if err := Fetch(clone, bundle); err != nil {
		t.Fatal(err)
	}
	if err := Checkout(clone, sha); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(clone, "installed.txt"), "from the install\n")
	before, err := Mark(clone)
	if err != nil {
		t.Fatal(err)
	}
	patch := filepath.Join(t.TempDir(), "run.patch")
	if n, err := Changes(clone, before, patch); err != nil || n != 0 {
		t.Fatalf("nothing changed: %d %v", n, err)
	}
	write(t, filepath.Join(clone, "a.txt"), "formatted\n")
	write(t, filepath.Join(clone, "gen", "out.bin"), "\x00\x01binary\n")
	write(t, filepath.Join(clone, "ignored", "cache"), "cache\n")
	if err := os.Remove(filepath.Join(clone, "b.txt")); err != nil {
		t.Fatal(err)
	}
	n, err := Changes(clone, before, patch)
	if err != nil || n != 3 {
		t.Fatalf("changes: %d %v; want 3", n, err)
	}
	if err := Apply(top, patch); err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(top, "a.txt")) != "formatted\n" || read(filepath.Join(top, "gen", "out.bin")) != "\x00\x01binary\n" {
		t.Fatal("a changed or added file did not come back")
	}
	if read(filepath.Join(top, "b.txt")) != "<none>" {
		t.Fatal("a removed file is still there")
	}
	if read(filepath.Join(top, "ignored", "cache")) != "<none>" || read(filepath.Join(top, "installed.txt")) != "<none>" {
		t.Fatal("an ignored file, or what was there before the mark, came back")
	}
	if staged := run(t, top, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("the index was changed: %q", staged)
	}
	if err := Apply(top, patch); err == nil {
		t.Fatal("a patch that no longer fits applied")
	}
	kept, err := Keep(top, patch)
	if want, _ := os.ReadFile(patch); err != nil || read(kept) != string(want) {
		t.Fatalf("kept %q %v", kept, err)
	}
}

// The project key is one for every worktree of a repo, and the path under the worktree is where the run starts.
func TestEveryWorktreeOfARepoIsOneProject(t *testing.T) {
	top := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	run(t, top, "worktree", "add", "-q", "-b", "other", wt)
	a, err := Project(top)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := Project(wt); err != nil || a != b {
		t.Fatalf("keys %q %q %v", a, b, err)
	}
	if err := os.MkdirAll(filepath.Join(wt, "go", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, rel, err := Top(filepath.Join(wt, "go", "x"))
	if real, _ := filepath.EvalSymlinks(wt); err != nil || got != real || rel != filepath.Join("go", "x") {
		t.Fatalf("top %q rel %q %v", got, rel, err)
	}
}

func TestLentFetchStartsNoGitMaintenance(t *testing.T) {
	top := repo(t)
	clone := filepath.Join(t.TempDir(), "clone")
	if err := Clone(clone); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(t.TempDir(), "full.bundle")
	if _, err := Bundle(top, []string{run(t, top, "rev-parse", "HEAD")}, nil, full); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	if err := Fetch(clone, full); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(read(trace), "\n") {
		if strings.Contains(line, "run_command:") && (strings.Contains(line, "maintenance run --auto") || strings.Contains(line, "gc --auto")) {
			t.Fatalf("the fetch started upkeep: %s", line)
		}
	}
}

func TestASnapshotIsCheckedOutAsUncommittedChangesOnTheAgentsHead(t *testing.T) {
	top := repo(t)
	head := run(t, top, "rev-parse", "HEAD")
	write(t, filepath.Join(top, "a.txt"), "edited\n")
	write(t, filepath.Join(top, "new", "b.txt"), "b\n")
	sha, _, err := Snapshot(top)
	if err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	bundle := filepath.Join(t.TempDir(), "b.bundle")
	if err := Clone(clone); err != nil {
		t.Fatal(err)
	}
	if _, err := Bundle(top, []string{sha}, nil, bundle); err != nil {
		t.Fatal(err)
	}
	if err := Fetch(clone, bundle); err != nil {
		t.Fatal(err)
	}
	if err := Checkout(clone, sha); err != nil {
		t.Fatal(err)
	}
	if got := run(t, clone, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD is %s; want the agent's %s", got, head)
	}
	if read(filepath.Join(clone, "a.txt")) != "edited\n" || read(filepath.Join(clone, "new", "b.txt")) != "b\n" {
		t.Fatal("the snapshot's files are not in the worktree")
	}
	if status := run(t, clone, "status", "--porcelain"); !strings.Contains(status, "M a.txt") || !strings.Contains(status, "?? new/") {
		t.Fatalf("status %q: want a.txt modified and new/ untracked", status)
	}
}
