package gitrun

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// away is another machine whose folders are under /away: it runs git in the test's repository there, and says which folders it was asked.
// The test that places it runs alone (no t.Parallel), so its fields need no lock.
type away struct {
	repo  string
	asked []string
}

func (a *away) Git(dir string, limit time.Duration, args ...string) Result {
	a.asked = append(a.asked, dir)
	return runHere(strings.Replace(dir, "/away", a.repo, 1), limit, args...)
}

func (a *away) Lines(dir, commit, path string, from, to int, limit time.Duration) (LinesResult, error) {
	a.asked = append(a.asked, dir)
	return Local{}.Lines(strings.Replace(dir, "/away", a.repo, 1), commit, path, from, to, limit)
}

func (a *away) IsDir(p string) (bool, error) {
	a.asked = append(a.asked, p)
	return Local{}.IsDir(strings.Replace(p, "/away", a.repo, 1))
}

func TestAFolderOnAnotherMachineIsReadThere(t *testing.T) {
	here := repo(t)
	write(t, here, "a.txt", "a\n")
	tgit(t, here, "commit", "-q", "-m", "seed")
	tgit(t, here, "checkout", "-q", "-b", "work")
	write(t, here, "a.txt", "b\n")
	tgit(t, here, "commit", "-q", "-m", "change")
	there := &away{repo: here}
	unplace := Place(func(dir string) (Machine, error) {
		switch {
		case strings.HasPrefix(dir, "/away"):
			return there, nil
		case strings.HasPrefix(dir, "/off"):
			return nil, errors.New("MacBook Air is offline")
		}
		return nil, nil
	})
	defer unplace()

	local := branchChange(t, here, "work")
	if local.ID == "" || len(there.asked) != 0 {
		t.Fatalf("the master's own folder is read here: %+v, asked there %v", local, there.asked)
	}
	got := branchChange(t, "/away", "work")
	if got.ID != local.ID || got.Tip != local.Tip || len(got.Files) != 1 || len(there.asked) == 0 {
		t.Fatalf("read there: %+v", got)
	}
	trunk := t.TempDir()
	tgit(t, trunk, "init", "-q", "-b", "trunk")
	tgit(t, trunk, "commit", "-q", "--allow-empty", "-m", "x")
	there.repo = trunk
	if b := DefaultBranch("/away"); b != "trunk" {
		t.Fatalf("the default branch is asked there: %q", b)
	}
	there.repo = here
	if !IsDir("/away") || !Elsewhere("/away") || Reach("/away") != nil || Elsewhere(here) {
		t.Fatal("the folder there is a folder, elsewhere and reached; the one here is not elsewhere")
	}

	r := Run("/off/project", "status")
	if r.RC != -1 || r.Stderr != "MacBook Air is offline" {
		t.Fatalf("an offline machine says so: %+v", r)
	}
	if err := Reach(filepath.Join("/off", "project")); err == nil || err.Error() != "MacBook Air is offline" {
		t.Fatalf("reach: %v", err)
	}
	if _, err := Unlanded("/off/project", "HEAD"); err == nil || !strings.Contains(err.Error(), "MacBook Air is offline") {
		t.Fatalf("a change read there names the machine: %v", err)
	}
	if IsDir("/off/project") || !Elsewhere("/off/project") {
		t.Fatal("a folder of an offline machine is no folder here, and is elsewhere")
	}

	unplace()
	if Elsewhere("/away") || Run("/away", "status").RC != -1 {
		t.Fatal("unplaced, every folder is read here")
	}
}
