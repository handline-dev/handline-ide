package worktreepool

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/gitrun"
)

func TestTakeAtRestoresEditsAndReusesTheDeskAfterWithdrawnStarts(t *testing.T) {
	r := newRig(t)
	base := r.git(r.repo, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(r.repo, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.repo, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edits, err := gitrun.ScratchCommit(context.Background(), r.repo, base, "Save edits", []string{"a.txt", "new.txt"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pin := PinAt{Ref: "refs/handline/work/1-0", SHA: base, Keep: "refs/handline/work/1-1", Edits: edits, EditsRef: "refs/handline/edits/1-0"}
	first, why, err := r.pool.TakeAt("alice", r.repo, pin)
	if err != nil || why != "" || first.EditsFailed {
		t.Fatalf("take: %+v %q %v", first, why, err)
	}
	data, err := os.ReadFile(filepath.Join(first.Path, "a.txt"))
	if err != nil || string(data) != "changed\n" || r.git(first.Path, "rev-parse", "HEAD") != base {
		t.Fatalf("restored %q: %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(first.Path, "new.txt")); err != nil {
		t.Fatal(err)
	}
	other := strings.Repeat("a", 40)
	r.git(first.Path, "update-ref", editsMarker+other, base)
	if _, _, err := r.pool.TakeAt("alice", r.repo, pin); err != nil {
		t.Fatal(err)
	}
	if gitrun.Run(first.Path, "rev-parse", "--verify", "--quiet", editsMarker+other).RC == 0 {
		t.Fatal("old marker was not removed")
	}
	for range 2 {
		again, why, err := r.pool.TakeAt("alice", r.repo, pin)
		if err != nil || why != "" || again.Path != first.Path || again.EditsFailed {
			t.Fatalf("withdrawn start: %+v %q %v", again, why, err)
		}
	}
}

func TestTakeAtStartsAtThePinWhenEditsCannotBeBrought(t *testing.T) {
	r := newRig(t)
	base := r.git(r.repo, "rev-parse", "HEAD")
	r.pool.BringEdits = func(Disk, string, string, string, string) error { return errors.New("offline") }
	pin := PinAt{SHA: base, Edits: strings.Repeat("a", 40), EditsRef: "refs/handline/edits/1-0"}
	got, why, err := r.pool.TakeAt("alice", r.repo, pin)
	if err != nil || why != "" || !got.EditsFailed || r.git(got.Path, "rev-parse", "HEAD") != base {
		t.Fatalf("fallback: %+v %q %v", got, why, err)
	}
}

func TestTakeAtLeavesIgnoredDestinationFilesAlone(t *testing.T) {
	r := newRig(t)
	held := r.take("alice")
	base := r.git(r.repo, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(r.repo, "private"), []byte("snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}
	edits, err := gitrun.ScratchCommit(context.Background(), r.repo, base, "Save edits", []string{"private"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.repo, ".git", "info", "exclude"), []byte("private\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(held.Path, "private"), []byte("local ignored"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, why, err := r.pool.TakeAt("alice", r.repo, PinAt{SHA: base, Edits: edits})
	if err != nil || why != "" || !got.EditsFailed {
		t.Fatalf("take %+v %q: %v", got, why, err)
	}
	data, err := os.ReadFile(filepath.Join(held.Path, "private"))
	if err != nil || string(data) != "local ignored" {
		t.Fatalf("ignored file %q: %v", data, err)
	}
}

// pin is a commit of its own in a second repository's history made on top of main, which the agent's folder is not at.
func (r *rig) pin() string {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.repo, "b.txt"), []byte("pinned\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git(r.repo, "add", "b.txt")
	r.git(r.repo, "commit", "-q", "-m", "pinned")
	sha := r.git(r.repo, "rev-parse", "HEAD")
	r.git(r.repo, "reset", "-q", "--hard", "HEAD~1")
	r.git(r.repo, "branch", "keep", sha)
	return sha
}

func (r *rig) takeAt(agent, sha string) (Taken, string) {
	r.t.Helper()
	got, why, err := r.pool.TakeAt(agent, r.repo, PinAt{Ref: "refs/handline/work/1-1", SHA: sha, Keep: "refs/handline/work/1-2"})
	if err != nil {
		r.t.Fatal(err)
	}
	return got, why
}

func TestTakeAtResetsACleanHeldFolderToThePinOnItsBranch(t *testing.T) {
	r := newRig(t)
	held := r.take("alice")
	sha := r.pin()
	got, why := r.takeAt("alice", sha)
	if why != "" || got.Path != held.Path || got.Branch != held.Branch {
		t.Fatalf("got %+v %q, want its held folder %s on %s", got, why, held.Path, held.Branch)
	}
	if head := r.git(got.Path, "rev-parse", "HEAD"); head != sha {
		t.Fatalf("folder is at %s, not the pin %s", head, sha)
	}
	if got.Repo != r.repo || got.Node != "" {
		t.Fatalf("repo and machine = %q, %q", got.Repo, got.Node)
	}
	if kept := r.git(r.repo, "rev-parse", "refs/handline/work/1-2"); kept != sha {
		t.Fatalf("the starting claim's ref is at %s, not the pin", kept)
	}
}

func TestTakeAtLeavesAFolderWithEditsAloneAndMakesANewDeskFromThePin(t *testing.T) {
	r := newRig(t)
	held := r.take("alice")
	if err := os.WriteFile(filepath.Join(held.Path, "a.txt"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sha := r.pin()
	got, why := r.takeAt("alice", sha)
	if why != "" || got.Path == held.Path || got.How != "new" {
		t.Fatalf("got %+v %q, want a new desk", got, why)
	}
	if head := r.git(got.Path, "rev-parse", "HEAD"); head != sha {
		t.Fatalf("new desk is at %s, not the pin", head)
	}
	if got.Branch == "" || got.Branch == held.Branch {
		t.Fatalf("new desk's branch %q must not be the other folder's %q", got.Branch, held.Branch)
	}
	if b, _ := os.ReadFile(filepath.Join(held.Path, "a.txt")); string(b) != "edited\n" {
		t.Fatalf("the edits of the held folder were lost: %q", b)
	}
}

func TestTakeAtWithoutAHeldFolderMakesOneAtThePin(t *testing.T) {
	r := newRig(t)
	sha := r.pin()
	got, why := r.takeAt("bob", sha)
	if why != "" || got.How != "new" || r.git(got.Path, "rev-parse", "HEAD") != sha {
		t.Fatalf("got %+v %q", got, why)
	}
	if r.holder(got.Path) != "bob" {
		t.Fatalf("holder = %q", r.holder(got.Path))
	}
}

func TestTakeAtPreservesIgnoredFilesInHeldFolder(t *testing.T) {
	r := newRig(t)
	held := r.take("alice")
	sha := r.pin()
	if err := os.WriteFile(filepath.Join(r.repo, ".git", "info", "exclude"), []byte("b.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(held.Path, "b.txt"), []byte("private\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, why := r.takeAt("alice", sha)
	if why != "" || got.Path == held.Path {
		t.Fatalf("got %+v %q, want a new folder", got, why)
	}
	data, err := os.ReadFile(filepath.Join(held.Path, "b.txt"))
	if err != nil || string(data) != "private\n" {
		t.Fatalf("ignored file: %q %v", data, err)
	}
}

func TestTakeAtBringsAMissingCommitAndRefusesWhenItStaysMissing(t *testing.T) {
	r := newRig(t)
	missing := strings.Repeat("a", 40)
	var asked []string
	r.pool.Bring = func(_ Disk, repo, ref, sha string) (string, error) {
		asked = append(asked, ref+" "+sha)
		return "waiting for a direct link", nil
	}
	got, why := r.takeAt("alice", missing)
	if why != "waiting for a direct link" || got.Path != "" || len(asked) != 1 {
		t.Fatalf("got %+v %q asked %v", got, why, asked)
	}
	r.pool.Bring = nil
	if _, why := r.takeAt("alice", missing); !strings.Contains(why, "is not in") {
		t.Fatalf("why = %q", why)
	}
	// the commit is in another repository only: Bring fetches it by its name, as the main computer's mirror is read
	src := r.newRepo("src")
	if err := os.WriteFile(filepath.Join(src, "c.txt"), []byte("far\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git(src, "add", "c.txt")
	r.git(src, "commit", "-q", "-m", "far")
	far := r.git(src, "rev-parse", "HEAD")
	r.pool.Bring = func(d Disk, repo, ref, want string) (string, error) {
		if res := d.Git(repo, gitLimit, "fetch", "-q", src, want); res.RC != 0 {
			return res.Stderr, nil
		}
		return "", nil
	}
	if got, why := r.takeAt("alice", far); why != "" || r.git(got.Path, "rev-parse", "HEAD") != far {
		t.Fatalf("after Bring: %+v %q", got, why)
	}
}

func TestTakeAtKeepsACleanFoldersOwnCommitsAndMakesANewDeskInstead(t *testing.T) {
	r := newRig(t)
	held := r.take("alice")
	if err := os.WriteFile(filepath.Join(held.Path, "mine.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.git(held.Path, "add", "mine.txt")
	r.git(held.Path, "commit", "-q", "-m", "mine")
	mine := r.git(held.Path, "rev-parse", "HEAD")
	sha := r.pin()
	got, why := r.takeAt("alice", sha)
	if why != "" || got.Path == held.Path || r.git(r.repo, "rev-parse", "refs/heads/"+held.Branch) != mine {
		t.Fatalf("got %+v %q: its branch must keep its own commit", got, why)
	}
}
