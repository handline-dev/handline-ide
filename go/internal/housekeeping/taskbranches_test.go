package housekeeping

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

// branchRepo is a clone of a bare origin, with a board whose tasks record branches in it.
type branchRepo struct {
	t           *testing.T
	root, clone string
	q           *sql.DB
	date        int64
	sweep       *TaskBranches
}

func newBranchRepo(t *testing.T) *branchRepo {
	r := &branchRepo{t: t, root: worktreeprune.Real(t.TempDir()), date: 1700000000}
	bare := filepath.Join(r.root, "origin.git")
	seed := filepath.Join(r.root, "seed")
	r.clone = filepath.Join(r.root, "clone")
	r.git(r.root, "init", "-q", "--bare", "-b", "main", bare)
	r.git(r.root, "init", "-q", "-b", "main", seed)
	r.git(seed, "commit", "-q", "--allow-empty", "-m", "start")
	r.git(seed, "push", "-q", bare, "main")
	r.git(r.root, "clone", "-q", bare, r.clone)
	r.git(r.clone, "config", "user.name", "t")
	r.git(r.clone, "config", "user.email", "t@t")
	r.q = storetest.Open(t)
	storetest.Exec(t, r.q, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'team', '', 0)")
	storetest.Exec(t, r.q, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'core', 'p1', 0)")
	r.sweep = &TaskBranches{Home: filepath.Join(r.root, "home"), Log: func(s string) { t.Log(s) }}
	return r
}

func (r *branchRepo) git(dir string, args ...string) string {
	r.t.Helper()
	g := gitrun.Run(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if g.RC != 0 {
		r.t.Fatalf("git %v in %s: %s", args, dir, g.Stderr)
	}
	return strings.TrimSpace(g.Stdout)
}

// commit makes an empty commit on branch with an author date of its own, which is what finds it again after a rebase.
func (r *branchRepo) commit(branch, from string) string {
	r.date++
	if from != "" {
		r.git(r.clone, "checkout", "-q", "-B", branch, from)
	} else {
		r.git(r.clone, "checkout", "-q", branch)
	}
	r.git(r.clone, "commit", "-q", "--allow-empty", "-m", branch, fmt.Sprintf("--date=%d +0000", r.date))
	r.git(r.clone, "checkout", "-q", "--detach")
	return r.git(r.clone, "rev-parse", "refs/heads/"+branch)
}

// record keeps branch as a finish of task tid read it: its commits off main.
func (r *branchRepo) record(tid int64, branch string) {
	r.t.Helper()
	tip := r.git(r.clone, "rev-parse", "refs/heads/"+branch)
	cs, err := gitrun.Unlanded(r.clone, tip)
	if err != nil {
		r.t.Fatal(err)
	}
	if err := db.RecordTaskChange(r.q, db.RecordedChange{Task: tid, Repo: r.clone, Branch: branch, Tip: tip, Commits: cs}, 1); err != nil {
		r.t.Fatal(err)
	}
}

// land puts branch's commits on origin's main as a rebase does: new shas, the same author dates.
func (r *branchRepo) land(branch string) {
	r.git(r.clone, "checkout", "-q", "-B", "main", "origin/main")
	for _, sha := range strings.Fields(r.git(r.clone, "rev-list", "--reverse", "refs/heads/"+branch, "--not", "origin/main")) {
		r.git(r.clone, "cherry-pick", "--allow-empty", "--keep-redundant-commits", sha)
	}
	r.git(r.clone, "push", "-q", "origin", "main")
	r.git(r.clone, "checkout", "-q", "--detach")
}

func (r *branchRepo) local(branch string) bool {
	return gitrun.Run(r.clone, "rev-parse", "--verify", "-q", "refs/heads/"+branch).RC == 0
}

func (r *branchRepo) onOrigin(branch string) bool {
	return strings.TrimSpace(r.git(r.clone, "ls-remote", "origin", "refs/heads/"+branch)) != ""
}

// pass runs one whole pass at now and writes its marks.
func (r *branchRepo) pass(now int64) {
	r.t.Helper()
	r.sweep.checked = 0
	if err := r.sweep.Check(r.q, now); err != nil {
		r.t.Fatal(err)
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r.sweep.mu.Lock()
		running := r.sweep.running
		r.sweep.mu.Unlock()
		if !running {
			break
		}
		if time.Now().After(end) {
			r.t.Fatal("the pass did not end")
		}
	}
	if err := r.sweep.Check(r.q, now); err != nil {
		r.t.Fatal(err)
	}
}

// A landed task's branches go, here and on origin, the older rework name too; a branch checked out waits, and one an open task recorded
// too; a discarded task's, a done one's not landed, and a landed one's holding a discarded task's commit go only after the keep; a branch
// nobody recorded is never touched; a reopen makes the branch again.
func TestClosedTasksBranchesGoByTheRule(t *testing.T) {
	r := newBranchRepo(t)
	now := time.Now().Unix()
	r.commit("core-first", "origin/main")
	r.record(1, "core-first")
	r.commit("core-second", "core-first") // the rework under a new name, which the second finish read
	r.record(1, "core-second")
	r.land("core-second")
	r.commit("core-busy", "origin/main")
	r.record(2, "core-busy")
	r.land("core-busy")
	r.commit("core-dropped", "origin/main")
	r.record(3, "core-dropped")
	r.commit("core-shared", "origin/main")
	r.record(4, "core-shared")
	r.land("core-shared")
	r.commit("core-shared", "") // a rework on the same branch, then discarded
	r.record(5, "core-shared")
	r.commit("core-held", "origin/main")
	r.record(6, "core-held")
	r.record(7, "core-held")
	r.land("core-held")
	r.commit("core-unlanded", "origin/main")
	r.record(8, "core-unlanded")
	r.git(r.clone, "branch", "person-own", "core-busy") // landed work, never recorded
	r.git(r.clone, "push", "-q", "origin", "core-first", "core-second", "core-busy", "core-dropped", "person-own", "core-shared")
	r.git(r.clone, "worktree", "add", "-q", filepath.Join(r.root, "busy"), "core-busy")
	storetest.Exec(t, r.q, fmt.Sprintf(`INSERT INTO tasks(id, title, owner, opened_by, created_at, done_evidence, done_at, discarded_by, discarded_at) VALUES
		(1, 'landed', 'a1', 'a1', 0, 'x', %[1]d, NULL, NULL), (2, 'busy', 'a1', 'a1', 0, 'x', %[1]d, NULL, NULL),
		(3, 'dropped', 'a1', 'a1', 0, NULL, NULL, 'a1', %[1]d), (4, 'shared', 'a1', 'a1', 0, 'x', %[1]d, NULL, NULL),
		(5, 'rework', 'a1', 'a1', 0, NULL, NULL, 'a1', %[1]d), (6, 'open', 'a1', 'a1', 0, NULL, NULL, NULL, NULL),
		(7, 'held', 'a1', 'a1', 0, 'x', %[1]d, NULL, NULL), (8, 'unlanded', 'a1', 'a1', 0, 'x', %[1]d, NULL, NULL)`, now-60))

	r.pass(now)
	for _, b := range []string{"core-first", "core-second"} {
		if r.local(b) || r.onOrigin(b) {
			t.Errorf("%s of the landed task stays: here %v, on origin %v", b, r.local(b), r.onOrigin(b))
		}
	}
	for _, b := range []string{"core-busy", "core-dropped", "person-own", "core-shared", "core-held", "core-unlanded"} {
		if !r.local(b) {
			t.Errorf("%s went: here %v, on origin %v", b, r.local(b), r.onOrigin(b))
		}
	}
	r.pass(now - 60 + UnlandedKeep - 1)
	for _, b := range []string{"core-dropped", "core-shared", "core-unlanded"} {
		if !r.local(b) {
			t.Errorf("%s went before the keep", b)
		}
	}
	r.pass(now - 60 + UnlandedKeep)
	for _, b := range []string{"core-dropped", "core-shared", "core-unlanded"} {
		if r.local(b) || r.onOrigin(b) {
			t.Errorf("%s stays after the keep", b)
		}
	}
	for _, b := range []string{"person-own", "core-busy", "core-held"} {
		if !r.local(b) {
			t.Errorf("%s went", b)
		}
	}

	storetest.Exec(t, r.q, "UPDATE tasks SET done_evidence = NULL, done_at = NULL WHERE id = 1")
	r.pass(now + UnlandedKeep)
	if !r.local("core-second") {
		t.Error("the reopened task's branch was not made again")
	}
}

// Origin's copy is deleted only as it was read: one moved since stays.
func TestOriginsBranchMovedSinceItWasReadStays(t *testing.T) {
	r := newBranchRepo(t)
	read := r.commit("core-moved", "origin/main")
	r.git(r.clone, "push", "-q", "origin", "core-moved")
	r.commit("core-moved", "")
	r.git(r.clone, "push", "-q", "origin", "core-moved")
	went, _ := deleteOnOrigin(r.clone, os.Environ(), map[string]string{"core-moved": read})
	if went["core-moved"] || !r.onOrigin("core-moved") {
		t.Fatalf("a branch moved since it was read was deleted: %v", went)
	}
	went, _ = deleteOnOrigin(r.clone, os.Environ(), map[string]string{"core-moved": r.git(r.clone, "rev-parse", "core-moved")})
	if !went["core-moved"] || r.onOrigin("core-moved") {
		t.Fatalf("the branch as read was not deleted: %v", went)
	}
}

// A rescue branch goes RescueKeep after the date in its name, in either form the daemon names one; any other branch never.
func TestARescueBranchIsOldByTheDateInItsName(t *testing.T) {
	day := func(s string) int64 {
		at, _ := time.ParseInLocation("2006-01-02", s, time.Local)
		return at.Unix()
	}
	for _, c := range []struct {
		branch string
		now    int64
		old    bool
	}{
		{"rescue/core-2-2026-01-01", day("2026-01-31"), true},
		{"rescue/core-2-2026-01-01", day("2026-01-30"), false},
		{"rescue/core-2026-01-01-3", day("2026-01-31"), true},
		{"rescue/core-20260101-120000", day("2026-01-31"), true},
		{"rescue/core-20260101-120000", day("2026-01-30"), false},
		{"core-2026-01-01", day("2027-01-01"), false},
	} {
		if got := rescueOld(c.branch, c.now); got != c.old {
			t.Errorf("rescueOld(%s) = %v", c.branch, got)
		}
	}
}

// A task merged into another lives and closes with it: its branch stays while that task is open, and goes by the rule once it closes.
func TestAMergedTasksBranchStaysWhileTheTaskItWentIntoIsOpen(t *testing.T) {
	r := newBranchRepo(t)
	now := time.Now().Unix()
	r.commit("core-merged", "origin/main")
	r.record(1, "core-merged")
	r.git(r.clone, "push", "-q", "origin", "core-merged")
	storetest.Exec(t, r.q, fmt.Sprintf(`INSERT INTO tasks(id, title, owner, opened_by, created_at, discarded_by, discarded_at, merged_into) VALUES
		(2, 'kept', 'a1', 'a1', 0, NULL, NULL, NULL), (1, 'folded', 'a1', 'a1', 0, 'a1', %d, 2)`, now-60))

	r.pass(now - 60 + UnlandedKeep)
	if !r.local("core-merged") || !r.onOrigin("core-merged") {
		t.Fatalf("the merged task's branch went while the task it went into is open: here %v, on origin %v", r.local("core-merged"), r.onOrigin("core-merged"))
	}
	storetest.Exec(t, r.q, fmt.Sprintf("UPDATE tasks SET discarded_by = 'a1', discarded_at = %d WHERE id = 2", now))
	r.pass(now + UnlandedKeep - 1)
	if !r.local("core-merged") {
		t.Fatal("the merged task's branch went before the keep of the task it went into")
	}
	r.pass(now + UnlandedKeep)
	if r.local("core-merged") || r.onOrigin("core-merged") {
		t.Fatal("the merged task's branch stays after the task it went into closed and the keep passed")
	}
}

// A landed task's branch that also holds an open task's commit made in the same second as its own (every agent of a clone commits under
// one email, so the two share an author key) stays: the commit is found by its sha, and it is not the landed task's.
func TestALandedTasksBranchHoldingAnOpenTasksCommitOfTheSameSecondStays(t *testing.T) {
	r := newBranchRepo(t)
	now := time.Now().Unix()
	r.commit("core-landed", "origin/main")
	r.record(1, "core-landed")
	r.land("core-landed")
	r.git(r.clone, "checkout", "-q", "core-landed")
	r.git(r.clone, "commit", "-q", "--allow-empty", "-m", "open work", fmt.Sprintf("--date=%d +0000", r.date)) // in the same second
	r.git(r.clone, "checkout", "-q", "--detach")
	open := r.git(r.clone, "rev-parse", "refs/heads/core-landed")
	cs, err := gitrun.Unlanded(r.clone, open)
	if err != nil || len(cs) == 0 || cs[len(cs)-1].SHA != open || cs[len(cs)-1].Key.Date != r.date { // the landed one too, when the land made it anew
		t.Fatalf("%+v %v", cs, err)
	}
	if err := db.RecordTaskChange(r.q, db.RecordedChange{Task: 2, Repo: r.clone, Branch: "core-open", Tip: open, Commits: cs[len(cs)-1:]}, 1); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.q, fmt.Sprintf(`INSERT INTO tasks(id, title, owner, opened_by, created_at, done_evidence, done_at) VALUES
		(1, 'landed', 'a1', 'a1', 0, 'x', %d), (2, 'open', 'a1', 'a1', 0, NULL, NULL)`, now-60))
	r.pass(now)
	if !r.local("core-landed") {
		t.Error("the branch holding the open task's commit went")
	}
}
