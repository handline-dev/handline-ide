package projectdir

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=user@example.com", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=user@example.com", "GIT_CONFIG_NOSYSTEM=1", "HOME="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// write makes each file of files (path to text), with its folders.
func write(t *testing.T, files map[string]string) {
	t.Helper()
	for path, text := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// project is a repository with an ignored .env, and a worktree beside it holding a change of each kind: staged, modified, added, removed
// and ignored.
func project(t *testing.T) (repo, wt string) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(root, "shop")
	in := func(dir string, rel ...string) string { return filepath.Join(append([]string{dir}, rel...)...) }
	write(t, map[string]string{in(repo, "a.txt"): "a\n", in(repo, "b.txt"): "b\n", in(repo, "gone.txt"): "gone\n",
		in(repo, ".gitignore"): ".env\nbuild/\n"})
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "first")
	write(t, map[string]string{in(repo, ".env"): "SECRET=1\n"})
	wt = filepath.Join(repo+".worktrees.noindex", "ann-1")
	git(t, repo, "worktree", "add", "-q", "-b", "ann", wt)
	write(t, map[string]string{in(wt, "a.txt"): "a staged\n"})
	git(t, wt, "add", "a.txt")
	write(t, map[string]string{in(wt, "b.txt"): "b changed\n", in(wt, "new", "c.txt"): "c\n", in(wt, "build", "out.bin"): "built\n"})
	os.Remove(in(wt, "gone.txt"))
	return repo, wt
}

// recorder takes what a target would and keeps the pieces, failing a write when failAt says.
type recorder struct {
	manifest any
	pieces   []string
	sum      string
	failAt   int
}

func (r *recorder) Name() string { return "Air" }

func (r *recorder) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	switch op {
	case "unpack":
		r.manifest = p["manifest"]
	case "write":
		if r.failAt > 0 && len(r.pieces)+1 >= r.failAt {
			return nil, errors.New("the link dropped")
		}
		r.pieces = append(r.pieces, p["data"].(string))
	case "unpacked":
		r.sum = p["sha256"].(string)
	}
	return map[string]any{"accepted": true}, nil
}

// replay gives this machine what the recorder kept, as the target would have had it over a link, which decodes a number as a
// json.Number.
func (r *recorder) replay() error {
	id := NewID()
	if _, err := Serve("unpack", map[string]any{"machine": "Studio", "id": id, "manifest": r.manifest}); err != nil {
		return err
	}
	for i, d := range r.pieces {
		if _, err := Serve("write", map[string]any{"machine": "Studio", "id": id, "seq": json.Number(strconv.Itoa(i)), "data": d}); err != nil {
			return err
		}
	}
	_, err := Serve("unpacked", map[string]any{"machine": "Studio", "id": id, "sha256": r.sum})
	return err
}

func TestAMovedProjectArrivesWithItsWorktreeAndItsUncommittedChanges(t *testing.T) {
	repo, wt := project(t)
	rec := &recorder{}
	m, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Worktrees) != 1 || m.Worktrees[0].Path != wt || strings.Join(m.Worktrees[0].Deleted, ",") != "gone.txt" {
		t.Fatalf("manifest %+v", m)
	}
	// The source is another machine: its folders go before the target puts them at the same paths.
	os.RemoveAll(repo)
	os.RemoveAll(filepath.Dir(wt))
	if err := rec.replay(); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(repo, ".env")) != "SECRET=1\n" {
		t.Fatal("the folder did not arrive whole")
	}
	if read(t, filepath.Join(wt, "b.txt")) != "b changed\n" || read(t, filepath.Join(wt, "new", "c.txt")) != "c\n" ||
		read(t, filepath.Join(wt, "a.txt")) != "a staged\n" {
		t.Fatal("the worktree's changes did not arrive")
	}
	if _, err := os.Stat(filepath.Join(wt, "gone.txt")); !os.IsNotExist(err) {
		t.Fatal("a file the worktree removed came back")
	}
	if _, err := os.Stat(filepath.Join(wt, "build")); !os.IsNotExist(err) {
		t.Fatal("an ignored folder of the worktree was carried")
	}
	status := git(t, wt, "status", "--porcelain")
	for _, want := range []string{"M  a.txt", " M b.txt", " D gone.txt", "?? new/"} {
		if !strings.Contains(status, want) {
			t.Fatalf("status lacks %q:\n%s", want, status)
		}
	}
	if git(t, wt, "branch", "--show-current") != "ann\n" {
		t.Fatal("the worktree is not on its branch")
	}
	if entries, _ := os.ReadDir(filepath.Dir(repo)); len(entries) != 2 {
		t.Fatalf("staging left behind: %v", entries)
	}
}

func TestAFailedCopyLeavesTheSourceAsItWasAndNothingOnTheTarget(t *testing.T) {
	repo, wt := project(t)
	before := git(t, wt, "status", "--porcelain")
	if _, err := Carry(Here{Label: "Mac mini"}, &recorder{failAt: 1}, []string{repo}); err == nil || !strings.Contains(err.Error(), "the link dropped") {
		t.Fatalf("err %v", err)
	}
	if git(t, wt, "status", "--porcelain") != before || read(t, filepath.Join(repo, ".env")) != "SECRET=1\n" {
		t.Fatal("the source changed")
	}
	streamsMu.Lock()
	n := len(streams)
	streamsMu.Unlock()
	if n != 0 {
		t.Fatalf("%d streams left under way", n)
	}
	// A target where the folder is already refuses before anything is written, and stages nothing.
	_, err := Carry(Here{Label: "Mac mini"}, Here{Label: "Air"}, []string{repo})
	if err == nil || !strings.Contains(err.Error(), "is there already") {
		t.Fatalf("err %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(repo)); len(entries) != 2 {
		t.Fatalf("staging left behind: %v", entries)
	}
}

// A file the source cannot read is a failed move that says which file, not a move that waits for ever on the stream it broke.
func TestAFileTheSourceCannotReadFailsTheMoveInsteadOfHangingIt(t *testing.T) {
	repo, _ := project(t)
	locked := filepath.Join(repo, "locked.txt")
	write(t, map[string]string{locked: "x\n"})
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(locked); err == nil { // a user who may read it anyway (root) cannot make the failure
		f.Close()
		t.Skip("the file is readable")
	}
	done := make(chan error, 1)
	go func() {
		_, err := Carry(Here{Label: "Mac mini"}, &recorder{}, []string{repo})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "locked.txt") {
			t.Fatalf("err %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the move hangs on a file it cannot read")
	}
	streamsMu.Lock()
	n := len(streams)
	streamsMu.Unlock()
	if n != 0 {
		t.Fatalf("%d streams left under way", n)
	}
}

func TestADamagedCopyIsNotPutInPlace(t *testing.T) {
	repo, wt := project(t)
	rec := &recorder{}
	if _, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo}); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(repo)
	os.RemoveAll(filepath.Dir(wt))
	rec.sum = strings.Repeat("0", 64)
	if err := rec.replay(); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("err %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(repo)); len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
}

func TestRemoveTakesTheOldFoldersButNeverTheHomeFolder(t *testing.T) {
	repo, wt := project(t)
	home := t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", home)
	got, err := Serve("remove", map[string]any{"machine": "Studio", "paths": []any{repo, wt, home}})
	if err != nil || got["removed"] != 2 {
		t.Fatalf("%v %v", got, err)
	}
	for _, p := range []string{repo, filepath.Dir(wt)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s is still there", p)
		}
	}
	if _, err := os.Stat(home); err != nil {
		t.Fatal("the home folder was removed")
	}
}

// A move's refusal names the machine it was asked of, as its caller knows it: the master that asks may sit at another one.
func TestAMovesRefusalNamesItsMachine(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	if _, err := (Here{Label: "Mac mini"}).Project("pack", map[string]any{"id": NewID(), "folders": []any{missing}}, 0); err == nil ||
		err.Error() != missing+" is not a folder on Mac mini (a link is not carried)" {
		t.Fatalf("pack: %v", err)
	}
	if _, err := Serve("read", map[string]any{"id": NewID()}); err == nil || !strings.Contains(err.Error(), "machine is the runner's own name") {
		t.Fatalf("a call naming no machine was served: %v", err)
	}
	if _, err := Serve("read", map[string]any{"id": NewID(), "machine": "Studio"}); err == nil || !strings.Contains(err.Error(), "under way on Studio:") {
		t.Fatalf("read: %v", err)
	}
}

func TestAWorktreeOutsideTheProjectIsRefused(t *testing.T) {
	repo, _ := project(t)
	elsewhere := filepath.Join(filepath.Dir(repo), "elsewhere")
	git(t, repo, "worktree", "add", "-q", "-b", "other", elsewhere)
	if _, err := Carry(Here{Label: "Mac mini"}, &recorder{}, []string{repo}); err == nil || !strings.Contains(err.Error(), elsewhere+" is a worktree") {
		t.Fatalf("err %v", err)
	}
}

func TestALinkTheWorktreeMadeAFolderArrivesAsAFolderAndWritesNothingThroughTheLink(t *testing.T) {
	repo, wt := project(t)
	shared := filepath.Join(filepath.Dir(repo), "shared")
	write(t, map[string]string{filepath.Join(shared, "a.md"): "theirs\n"})
	if err := os.Symlink("../../shared", filepath.Join(wt, "docs")); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "docs")
	git(t, wt, "commit", "-q", "-m", "link")
	os.Remove(filepath.Join(wt, "docs"))
	write(t, map[string]string{filepath.Join(wt, "docs", "a.md"): "mine\n"})
	rec := &recorder{}
	if _, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo}); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(repo)
	os.RemoveAll(filepath.Dir(wt))
	if err := rec.replay(); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(shared, "a.md")) != "theirs\n" || read(t, filepath.Join(wt, "docs", "a.md")) != "mine\n" {
		t.Fatal("the folder did not arrive as a folder, or the link was written through")
	}
}

// Here is this machine as a move reaches it, by the name people know it by.
type Here struct{ Label string }

func (h Here) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	return Serve(op, WithMachine(p, h.Label))
}

func (h Here) Name() string { return h.Label }

func TestAWatchedCarryTellsTheBytesTheStreamHoldsAndCarriesAllOfThem(t *testing.T) {
	repo, _ := project(t)
	rec := &recorder{}
	var total, last int64
	var placing []int
	w := &Watch{Copying: func(n int64) { total = n }, Carried: func(n int64) { last = n }, Placing: func(n int) { placing = append(placing, n) }}
	if _, err := CarryWatched(Here{Label: "Mac mini"}, rec, []string{repo}, w); err != nil {
		t.Fatal(err)
	}
	var held int64
	for _, piece := range rec.pieces {
		b, err := base64.StdEncoding.DecodeString(piece)
		if err != nil {
			t.Fatal(err)
		}
		held += int64(len(b))
	}
	if total != held || total == 0 {
		t.Fatalf("pack said %d bytes, the stream held %d", total, held)
	}
	if last != total {
		t.Fatalf("carried %d of %d at the end", last, total)
	}
	if len(placing) != 1 || placing[0] != 1 {
		t.Fatalf("placing %v: one worktree outside the folder", placing)
	}
}

func TestAStatusOfAMoveNotBeingPlacedIsNothingMade(t *testing.T) {
	got, err := Serve("status", map[string]any{"machine": "Air", "id": NewID()})
	if err != nil || countOf(got["made"]) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestACountComesFromAnIntAnInt64OrALinksNumber(t *testing.T) {
	if countOf(3) != 3 || countOf(int64(4)) != 4 || countOf(json.Number("5")) != 5 || countOf("x") != 0 || countOf(nil) != 0 {
		t.Fatal("countOf")
	}
}
