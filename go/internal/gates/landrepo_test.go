package gates

import (
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

// A merge closes a task only when the pull request is in the repository the task's holder works in: the watch names o/r on GitHub, and
// the origin of the holder's folder must be that repository. A commit merged in another repository can be on this one's default branch
// too (a fork, a mirror), and says nothing of the work here: the task is given back with both names. So is one whose origin is no
// remote on a host, which cannot be told to be it, and one on another host (a GitLab project of the same name). Names that differ only in case are one repository. The clone holds the merge in
// every case here, so only the repository decides.
func TestAMergeInAnotherRepositoryDoesNotCloseTheTask(t *testing.T) {
	rig := func(origin string) (*landRig, string) {
		r := newLandRig(t, "main")
		r.exec("UPDATE tasks SET watch_vendor = 'github' WHERE id = 1")
		r.s.Vendors["github"] = r.s.Vendors["test"]
		sha := r.merge("main")
		gitAt(t, r.repo, "fetch", "-q", "origin", "main")
		if origin != "" {
			gitAt(t, r.repo, "remote", "set-url", "origin", origin)
		}
		fetched := 0
		r.s.Fetch = func(string) error { fetched++; return nil }
		r.pass(1000)
		if (fetched != 0) != strings.EqualFold(origin, "https://github.com/o/r.git") {
			t.Fatalf("origin %q: fetched %d times", origin, fetched)
		}
		return r, sha
	}
	for origin, why := range map[string]string{
		"https://github.com/other/r.git": "repository here is other/r: a merge in one is not looked for in the other",
		"git@github.com:o/r-fork.git":    "repository here is o/r-fork: a merge in one is not looked for in the other",
		"":                               "repository here is no remote on a host, so it cannot be told to be that one",
		"git@gitlab.com:o/r.git":         "repository here is gitlab.com/o/r: a merge in one is not looked for in the other",
	} {
		r, sha := rig(origin)
		e, _, blockers := r.task(2)
		gate, _, _ := r.task(1)
		if e != "" || blockers != 0 || !strings.HasPrefix(gate, "merged "+sha+"; T2 not closed: its pull request is in o/r, and ") || !strings.HasSuffix(gate, why) {
			t.Fatalf("origin %q: T2 %q (%d blockers), the gate %q", origin, e, blockers, gate)
		}
		if !strings.Contains(r.comments(), why) {
			t.Fatalf("origin %q: the comment says why: %s", origin, r.comments())
		}
	}
	for _, origin := range []string{"https://github.com/o/r.git", "https://github.com/O/R.git"} {
		r, sha := rig(origin)
		if e, by, _ := r.task(2); e != sha || by != r.bob {
			t.Fatalf("origin %q: T2 done %q by %q, want the merge commit by its holder", origin, e, by)
		}
	}
}

// A merge of a pull request in the repository of another folder of the holder's workspace closes the task: the holder works in folder
// A, whose origin is another repository, and the pull request's repository is folder B's origin. The merge commit is checked in B.
func TestAMergeInAnotherFolderOfTheWorkspaceClosesTheTask(t *testing.T) {
	r := newLandRig(t, "main")
	r.exec("UPDATE tasks SET watch_vendor = 'github' WHERE id = 1")
	r.s.Vendors["github"] = r.s.Vendors["test"]
	sha := r.merge("main")
	gitAt(t, r.repo, "remote", "set-url", "origin", "https://github.com/o/r.git")
	app := t.TempDir()
	gitAt(t, app, "init", "-q", "-b", "main")
	gitAt(t, app, "commit", "-q", "--allow-empty", "-m", "app")
	gitAt(t, app, "remote", "add", "origin", "https://github.com/o/app.git")
	teamtest.Set(t, r.home, "shop/bob", "repo", app)
	r.exec("UPDATE workspaces SET added_folders = json_array(?) WHERE name = 'shop'", r.repo)
	// with the agent's own folder a clone of the same repository that lacks the merge, a fetch that fails in the other folder holds
	// the task, since the merge may be there
	gitAt(t, app, "remote", "set-url", "origin", "https://github.com/o/r.git")
	r.s.Fetch = func(repo string) error {
		if repo == r.repo {
			return errors.New("offline")
		}
		return nil
	}
	for i := 0; i < UnlandedReads+1; i++ {
		r.pass(1000)
	}
	if e, _, blockers := r.task(2); e != "" || blockers != 1 {
		t.Fatalf("a failed fetch gave T2 back or closed it: %q, %d blockers; %v", e, blockers, r.comments())
	}
	gitAt(t, r.repo, "fetch", "-q", r.origin, "main:refs/remotes/origin/main")
	gitAt(t, app, "remote", "set-url", "origin", "https://github.com/o/app.git")
	var fetched []string
	r.s.Fetch = func(repo string) error { fetched = append(fetched, repo); return nil }
	r.pass(1000)
	if e, by, _ := r.task(2); e != sha || by != r.bob {
		t.Fatalf("T2 done %q by %q, want the merge commit by its holder; gate %v", e, by, r.comments())
	}
	if len(fetched) != 1 || fetched[0] != r.repo {
		t.Fatalf("only the folder whose origin is the pull request's is fetched: %v", fetched)
	}
}

// A pull request a task names by number alone is read in the GitHub origin of the holder's own folder, else of the first other folder
// of its workspace that has one.
func TestAPullRequestByNumberIsReadInTheFirstFolderWithAGitHubOrigin(t *testing.T) {
	home := t.TempDir()
	folder := func(origin string) string {
		dir := t.TempDir()
		gitAt(t, dir, "init", "-q")
		if origin != "" {
			gitAt(t, dir, "remote", "add", "origin", origin)
		}
		return dir
	}
	own, server := folder(""), folder("git@github.com:o/server.git")
	teamtest.Set(t, home, "shop/bob", "repo", own)
	d := teamtest.DB(t, home)
	if _, err := d.Exec("UPDATE workspaces SET added_folders = json_array(?) WHERE name = 'shop'", server); err != nil {
		t.Fatal(err)
	}
	s := &Sweep{DB: d, Home: home}
	bob := teamtest.Key(t, home, "shop/bob")
	if got := s.originOf(bob); got != "o/server" {
		t.Fatalf("its own folder has no origin: %q", got)
	}
	gitAt(t, own, "remote", "add", "origin", "https://github.com/o/app.git")
	if got := s.originOf(bob); got != "o/app" {
		t.Fatalf("its own folder first: %q", got)
	}
}
