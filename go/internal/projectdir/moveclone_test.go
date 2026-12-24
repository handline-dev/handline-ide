package projectdir

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// cloneRec is a target that takes a clone without making it (the test makes it where the stream is replayed) and says what a clone of
// remote holds.
type cloneRec struct {
	recorder
	remote string
	cloned []string
	gone   []string
	refuse bool
}

func (c *cloneRec) Project(op string, p map[string]any, wait time.Duration) (map[string]any, error) {
	switch op {
	case "clone":
		if c.refuse {
			return nil, refuse("", "git clone failed: Repository not found")
		}
		c.cloned = append(c.cloned, p["path"].(string))
		return map[string]any{"path": p["path"]}, nil
	case "have":
		tmp, err := os.MkdirTemp("", "have")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		if out, err := exec.Command("git", "clone", "-q", c.remote, filepath.Join(tmp, "c")).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("%w: %s", err, out)
		}
		have := haveOf([]string{filepath.Join(tmp, "c")})
		return map[string]any{"have": map[string][]string{p["paths"].([]string)[0]: have[filepath.Join(tmp, "c")]}}, nil
	case "remove":
		c.gone = append(c.gone, p["paths"].([]string)...)
		return map[string]any{"removed": 1}, nil
	}
	return c.recorder.Project(op, p, wait)
}

// withRemote is project with a remote it was cloned from: the remote holds only the first commit, and the repository has a commit it
// lacks, a branch of the worktree with one more, and in the folder a change, a new file, ignored files, and a big ignored folder.
func withRemote(t *testing.T) (repo, wt, remote string) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	remote = filepath.Join(root, "remote.git")
	git(t, root, "init", "-q", "--bare", "-b", "main", remote)
	repo = filepath.Join(root, "shop")
	git(t, root, "clone", "-q", remote, repo)
	write(t, map[string]string{filepath.Join(repo, "a.txt"): "a\n", filepath.Join(repo, ".gitignore"): ".env\nnode_modules/\nweights/\n"})
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "first")
	git(t, repo, "push", "-q", "origin", "HEAD:main")
	write(t, map[string]string{filepath.Join(repo, "b.txt"): "b\n"})
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "local only")
	git(t, repo, "remote", "set-url", "origin", "https://example.test/shop.git")
	git(t, repo, "config", "user.email", "user@example.com")
	wt = filepath.Join(repo+".worktrees.noindex", "ann-1")
	git(t, repo, "worktree", "add", "-q", "-b", "ann", wt)
	write(t, map[string]string{filepath.Join(wt, "c.txt"): "c\n"})
	git(t, wt, "add", "-A")
	git(t, wt, "commit", "-q", "-m", "ann's")
	write(t, map[string]string{filepath.Join(wt, "a.txt"): "a in ann\n", filepath.Join(repo, "a.txt"): "a changed\n",
		filepath.Join(repo, "new.txt"): "new\n", filepath.Join(repo, ".env"): "SECRET=1\n", filepath.Join(repo, "node_modules", "x", "i.js"): "x\n",
		filepath.Join(repo, ".handline-move"): "a file of the user's own\n"})
	git(t, wt, "add", "a.txt")
	git(t, repo, "add", "new.txt")
	big := filepath.Join(repo, "weights")
	if err := os.MkdirAll(big, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(big, "model.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(IgnoredFolderLimit + 1); err != nil { // sparse: it takes no disk
		t.Fatal(err)
	}
	f.Close()
	return repo, wt, remote
}

func TestAClonedFolderArrivesFromItsRemoteWithOnlyWhatTheRemoteLacksSent(t *testing.T) {
	repo, wt, remote := withRemote(t)
	headMain, headAnn := strings.TrimSpace(git(t, repo, "rev-parse", "main")), strings.TrimSpace(git(t, wt, "rev-parse", "HEAD"))
	rec := &cloneRec{remote: remote}
	var cloning, cloned int
	var sent int64
	man, err := CarryWatched(Here{Label: "Mac mini"}, rec, []string{repo}, &Watch{Cloning: func(n int) { cloning = n }, Cloned: func(n int) { cloned = n },
		Copying: func(n int64) { sent = n }})
	if err != nil {
		t.Fatal(err)
	}
	if cloning != 1 || cloned != 1 || strings.Join(rec.cloned, ",") != repo || strings.Join(man.Cloned(), ",") != repo {
		t.Fatalf("cloning %d cloned %d %v %v", cloning, cloned, rec.cloned, man.Cloned())
	}
	if sent > 1<<20 {
		t.Fatalf("%d bytes sent: the folder went whole", sent)
	}
	if strings.Join(man.Kept(), ",") != filepath.Join(repo, "weights") {
		t.Fatalf("kept %v", man.Kept())
	}
	// The source is another machine: its folders go, and the target has the clone its remote gives.
	os.RemoveAll(repo)
	os.RemoveAll(filepath.Dir(wt))
	git(t, filepath.Dir(repo), "clone", "-q", remote, repo)
	if err := rec.replay(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(git(t, repo, "rev-parse", "main")) != headMain || git(t, repo, "branch", "--show-current") != "main\n" {
		t.Fatal("the commit the remote lacked did not arrive on its branch")
	}
	if strings.TrimSpace(git(t, wt, "rev-parse", "HEAD")) != headAnn || git(t, wt, "branch", "--show-current") != "ann\n" {
		t.Fatal("the worktree is not on its branch at its commit")
	}
	for path, want := range map[string]string{filepath.Join(repo, "a.txt"): "a changed\n", filepath.Join(repo, "new.txt"): "new\n",
		filepath.Join(repo, ".env"): "SECRET=1\n", filepath.Join(repo, "node_modules", "x", "i.js"): "x\n", filepath.Join(wt, "a.txt"): "a in ann\n",
		filepath.Join(wt, "c.txt"): "c\n"} {
		if read(t, path) != want {
			t.Fatalf("%s is not as it was", path)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, "weights")); !os.IsNotExist(err) {
		t.Fatal("an ignored folder over the limit was sent")
	}
	if git(t, repo, "config", "user.email") != "user@example.com\n" {
		t.Fatal("the folder's git config was not kept")
	}
	if status := git(t, repo, "status", "--porcelain"); !strings.Contains(status, " M a.txt") || !strings.Contains(status, "A  new.txt") || !strings.Contains(status, "?? .handline-move") {
		t.Fatalf("status:\n%s", status)
	}
	if status := git(t, wt, "status", "--porcelain"); !strings.Contains(status, "M  a.txt") {
		t.Fatalf("the worktree's staged change came unstaged:\n%s", status)
	}
	if entries, _ := os.ReadDir(filepath.Dir(repo)); slices.ContainsFunc(entries, func(e os.DirEntry) bool { return strings.Contains(e.Name(), ".moving-") }) {
		t.Fatalf("staging left behind: %v", entries)
	}
}

func TestAFolderTheTargetCannotCloneIsSentWholeButForItsBigIgnoredFolders(t *testing.T) {
	repo, wt, remote := withRemote(t)
	rec := &cloneRec{remote: remote, refuse: true}
	man, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo})
	if err != nil {
		t.Fatal(err)
	}
	if len(man.Cloned()) != 0 || len(rec.cloned) != 0 {
		t.Fatalf("cloned %v", man.Cloned())
	}
	os.RemoveAll(repo)
	os.RemoveAll(filepath.Dir(wt))
	if err := rec.replay(); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(repo, ".env")) != "SECRET=1\n" || git(t, repo, "log", "--format=%s", "-1") != "local only\n" {
		t.Fatal("the folder did not arrive whole")
	}
	if _, err := os.Stat(filepath.Join(repo, "weights")); !os.IsNotExist(err) {
		t.Fatal("an ignored folder over the limit was sent")
	}
}

func TestAFolderWithNoRemoteIsNeverCloned(t *testing.T) {
	repo, _ := project(t)
	rec := &cloneRec{}
	if _, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo}); err != nil || len(rec.cloned) != 0 {
		t.Fatalf("%v %v", err, rec.cloned)
	}
}

func TestAFailureAfterTheCloneRemovesTheClone(t *testing.T) {
	repo, _, remote := withRemote(t)
	rec := &cloneRec{remote: remote, recorder: recorder{failAt: 1}}
	if _, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo}); err == nil {
		t.Fatal("no failure")
	}
	if strings.Join(rec.gone, ",") != repo {
		t.Fatalf("removed %v", rec.gone)
	}
}

func TestARemoveKeepsTheFoldersItIsToKeepAndRemovesTheRest(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	folder := filepath.Join(root, "shop")
	write(t, map[string]string{filepath.Join(folder, "a.txt"): "a", filepath.Join(folder, "sub", "weights", "m.bin"): "m", filepath.Join(folder, "sub", "b.txt"): "b",
		filepath.Join(folder, "other", "c.txt"): "c"})
	remove([]string{folder}, []string{filepath.Join(folder, "sub", "weights")})
	if read(t, filepath.Join(folder, "sub", "weights", "m.bin")) != "m" {
		t.Fatal("the kept folder was touched")
	}
	for _, gone := range []string{"a.txt", "sub/b.txt", "other"} {
		if _, err := os.Stat(filepath.Join(folder, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s stayed", gone)
		}
	}
}

func TestAFolderWithAStashOrAnUntrackedRepositoryInsideIsSentWholeNotCloned(t *testing.T) {
	repo, wt, remote := withRemote(t)
	git(t, repo, "stash", "-q", "--include-untracked")
	rec := &cloneRec{remote: remote}
	man, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo})
	if err != nil || len(rec.cloned) != 0 || len(man.Cloned()) != 0 {
		t.Fatalf("%v cloned %v", err, rec.cloned)
	}
	git(t, repo, "stash", "drop", "-q")
	git(t, filepath.Join(repo, ".."), "init", "-q", filepath.Join(repo, "vendor", "lib"))
	_ = wt
	write(t, map[string]string{filepath.Join(repo, "vendor", "lib", "l.txt"): "l\n"})
	git(t, filepath.Join(repo, "vendor", "lib"), "add", "-A")
	git(t, filepath.Join(repo, "vendor", "lib"), "commit", "-q", "-m", "lib")
	rec = &cloneRec{remote: remote}
	_ = rec
	rec = &cloneRec{remote: remote}
	if _, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo}); err != nil || len(rec.cloned) != 0 {
		t.Fatalf("%v cloned %v", err, rec.cloned)
	}
}

// A file of the working tree takes the place of a whole folder the checkout made there.
func TestAnOverlayedFileReplacesAFolderTheCheckoutMade(t *testing.T) {
	root := t.TempDir()
	staged, dest := filepath.Join(root, "staged"), filepath.Join(root, "dest")
	write(t, map[string]string{filepath.Join(staged, "d"): "now a file\n", filepath.Join(dest, "d", "inner", "x.txt"): "x\n"})
	if err := overlay(staged, dest, ""); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dest, "d")) != "now a file\n" {
		t.Fatal("the file did not take the folder's place")
	}
}

func TestAClonedWorktreeWithNothingToCarryArrivesOnItsBranch(t *testing.T) {
	repo, wt, remote := withRemote(t)
	git(t, wt, "reset", "-q", "--hard")
	git(t, wt, "clean", "-fdq")
	rec := &cloneRec{remote: remote}
	if _, err := CarryWatched(Here{Label: "Mac mini"}, rec, []string{repo}, &Watch{}); err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(git(t, wt, "rev-parse", "HEAD"))
	os.RemoveAll(repo)
	os.RemoveAll(filepath.Dir(wt))
	git(t, filepath.Dir(repo), "clone", "-q", remote, repo)
	if err := rec.replay(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(git(t, wt, "rev-parse", "HEAD")) != head || git(t, wt, "branch", "--show-current") != "ann\n" {
		t.Fatal("the clean worktree is not on its branch at its commit")
	}
}
