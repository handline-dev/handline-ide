package worktreepool

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

var here = on(Local{})

type rig struct {
	t    *testing.T
	db   *sql.DB
	repo string
	pool *Pool
	at   int64
}

func newRig(t *testing.T) *rig {
	t.Helper()
	d, err := store.Open(filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	r := &rig{t: t, db: d, at: 1000}
	r.repo = r.newRepo("proj")
	r.pool = &Pool{DB: d,
		Base:   func(gitrun.Git, string, string) (string, string, error) { return "main", "local main", nil },
		Branch: func(agent string) string { return agent + "-work" },
		Now:    func() time.Time { r.at++; return time.Unix(r.at, 0) }}
	return r
}

// newRepo is a new repository named name with one commit on main.
func (r *rig) newRepo(name string) string {
	repo := filepath.Join(r.t.TempDir(), name)
	os.MkdirAll(repo, 0o755)
	r.git(repo, "init", "-q", "-b", "main")
	r.git(repo, "config", "user.email", "t@example.com")
	r.git(repo, "config", "user.name", "t")
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644)
	r.git(repo, "add", "a.txt")
	r.git(repo, "commit", "-q", "-m", "first")
	return canonical(repo)
}

func TestADeskBesideIsTheAgentsOwnOnItsMainBranchNameAndLeavesItsMainDeskOnRecord(t *testing.T) {
	r := newRig(t)
	main := r.take("alice")
	server := r.newRepo("server")
	beside, why, err := r.pool.TakeBeside("alice", server, main.Branch)
	if err != nil || why != "" {
		t.Fatal(err, why)
	}
	if beside.How != "new" || filepath.Dir(beside.Path) != canonical(worktreepaths.Dir(server)) || beside.Branch != main.Branch {
		t.Fatalf("a new desk of the other repo on the same branch name: %+v", beside)
	}
	if r.holder(beside.Path) != "alice" {
		t.Fatalf("held by its agent: %q", r.holder(beside.Path))
	}
	var wt, branch string
	if err := r.db.QueryRow("SELECT worktree, branch FROM agent_state WHERE agent = 'alice'").Scan(&wt, &branch); err != nil {
		t.Fatal(err)
	}
	if wt != main.Path || branch != main.Branch {
		t.Fatalf("the folder it works in stays its main desk: %s %s", wt, branch)
	}
	if again, _, _ := r.pool.TakeBeside("alice", server, main.Branch); again.Path != beside.Path || again.How != "held" {
		t.Fatalf("the next launch takes the same desk: %+v", again)
	}
	if other, _, _ := r.pool.TakeBeside("bob", server, "bob-work"); other.Path == beside.Path {
		t.Fatalf("never another agent's: %+v", other)
	}
	if r.take("alice").Path != main.Path {
		t.Fatal("its main desk is still the one it takes")
	}
	if got, why, _ := r.pool.TakeBeside("carol", server, "main"); why != "" || got.Branch != "carol-work" {
		t.Fatalf("a branch the repository's own checkout has gives its own name: %+v %s", got, why)
	}
	plain := t.TempDir()
	if got, _, _ := r.pool.TakeBeside("alice", plain, main.Branch); got.Path != canonical(plain) || got.How != "plain folder" {
		t.Fatalf("a plain folder as it is: %+v", got)
	}
}

func (r *rig) git(dir string, args ...string) string {
	r.t.Helper()
	res := gitrun.RunTimeout(dir, time.Minute, args...)
	if res.RC != 0 {
		r.t.Fatalf("git %v in %s: %s", args, dir, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

func (r *rig) take(agent string) Taken {
	r.t.Helper()
	got, why, err := r.pool.TakeFrom(agent, r.repo, "")
	if err != nil || why != "" {
		r.t.Fatalf("take %s: %v %s", agent, err, why)
	}
	return got
}

func (r *rig) holder(desk string) string {
	var h sql.NullString
	if err := r.db.QueryRow("SELECT holder FROM worktree_folders WHERE path = ?", desk).Scan(&h); err != nil {
		r.t.Fatal(err)
	}
	return h.String
}

func TestANewFolderIsTheAgentsNameWithAHexEndOnItsBranchWithSetup(t *testing.T) {
	r := newRig(t)
	var setups []string
	r.pool.Setup = func(agent, repo, desk string, _ Disk) string {
		setups = append(setups, agent)
		return "set up"
	}
	r.pool.Name = func(agent string) string { return agent + "-name" }
	a := r.take("ann")
	base := filepath.Base(a.Path)
	if a.How != "new" || !regexp.MustCompile(`^ann-name-[0-9a-f]{6}$`).MatchString(base) || filepath.Dir(a.Path) != canonical(worktreepaths.Dir(r.repo)) {
		t.Fatalf("first take: %+v", a)
	}
	if a.Branch != "ann-work" || here.head(a.Path) != "ann-work" || len(a.Said) != 2 || len(setups) != 1 {
		t.Fatalf("branch or setup: %+v %v", a, setups)
	}
	var last, branch string
	r.db.QueryRow("SELECT worktree, branch FROM agent_state WHERE agent = 'ann'").Scan(&last, &branch)
	if last != a.Path || branch != "ann-work" || r.holder(a.Path) != "ann" {
		t.Fatalf("agent_state: %s %s", last, branch)
	}
	if again := r.take("ann"); again.Path != a.Path || again.How != "held" || len(setups) != 1 {
		t.Fatalf("the same folder again: %+v", again)
	}
}

// The founder's case: a closed agent keeps its folder however many others wake in between, so its conversation resumes there.
func TestTwoAgentsNeverShareAFolderAndAClosedOnesStaysItsOwn(t *testing.T) {
	r := newRig(t)
	d := r.take("ann").Path
	r.db.Exec("UPDATE agent_state SET closed_at = 5 WHERE agent = 'ann'")
	for _, a := range []string{"bob", "cat", "dan"} {
		if got := r.take(a); got.Path == d {
			t.Fatalf("%s took ann's folder", a)
		}
	}
	if got := r.take("ann"); got.Path != d || got.How != "held" || r.holder(d) != "ann" {
		t.Fatalf("ann's own folder: %+v", got)
	}
}

func TestTwoTakesAtOnceNeverShareAFolder(t *testing.T) {
	r := newRig(t)
	var wg sync.WaitGroup
	got := make([]string, 6)
	for i, a := range []string{"ann", "bob", "cat", "dan", "eve", "fay"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tk, why, err := r.pool.TakeFrom(a, r.repo, "")
			if err != nil || why != "" {
				t.Errorf("%s: %v %s", a, err, why)
			}
			got[i] = tk.Path
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, p := range got {
		if seen[p] {
			t.Fatalf("shared folder %s: %v", p, got)
		}
		seen[p] = true
	}
}

func TestAFounderPinnedFolderGoesToNoAgent(t *testing.T) {
	r := newRig(t)
	d := r.take("ann").Path
	r.free("ann")
	if err := Pin(r.db, d, Founder); err != nil {
		t.Fatal(err)
	}
	if got := r.take("ann"); got.Path == d {
		t.Fatal("a founder's folder went to an agent, even its last user")
	}
	if err := Pin(r.db, filepath.Join(r.repo, "nope"), "cat"); err == nil {
		t.Fatal("pinning a folder that is not a desk")
	}
}

func TestAWakeMakesAFolderThatIsGoneAgainAtTheSamePath(t *testing.T) {
	r := newRig(t)
	d := r.take("ann").Path
	os.WriteFile(filepath.Join(d, "a.txt"), []byte("two\n"), 0o644)
	r.git(d, "commit", "-q", "-am", "two")
	r.git(r.repo, "worktree", "remove", d)
	r.take("bob") // another agent's wake in between neither takes the path nor drops its row
	got := r.take("ann")
	if got.Path != d || got.How != "made again" || here.head(d) != "ann-work" || r.git(d, "show", "HEAD:a.txt") != "two" {
		t.Fatalf("made again: %+v", got)
	}
}

func TestAdoptKeepsTheOldFoldersAsTheyAreHeldByTheirAgents(t *testing.T) {
	r := newRig(t)
	old := filepath.Join(worktreepaths.Dir(r.repo), "handline.architect")
	r.git(r.repo, "worktree", "add", "-q", "-b", "story4", old)
	stray := filepath.Join(t.TempDir(), "elsewhere")
	r.git(r.repo, "worktree", "add", "-q", "--detach", stray)
	mine := filepath.Join(worktreepaths.Dir(r.repo), "founders")
	r.git(r.repo, "worktree", "add", "-q", "-b", "mine", mine)
	old, mine = canonical(old), canonical(mine)
	r.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES('a2','IDLE',1,?)", r.repo+"::"+old)
	n, err := r.pool.Adopt("a1", r.repo)
	if err != nil || n != 3 {
		t.Fatalf("adopted %d: %v (the folders under the worktrees dir and the stray one, not the repo's own)", n, err)
	}
	if r.holder(canonical(stray)) != "" {
		t.Fatal("a stray worktree nobody records has no holder")
	}
	if r.holder(old) != "a2" {
		t.Fatal("the agent working in it holds it")
	}
	pin := func(path string) string {
		var p sql.NullString
		r.db.QueryRow("SELECT pinned_to FROM worktree_folders WHERE path = ?", path).Scan(&p)
		return p.String
	}
	if pin(mine) != "" || pin(old) != "" || r.holder(mine) != "" {
		t.Fatalf("an unrecorded folder is neither held nor pinned: pins %q and %q, holder %q", pin(mine), pin(old), r.holder(mine))
	}
	if got := r.take("bob"); got.Path == mine {
		t.Fatalf("bob was given someone's folder: %+v", got)
	}
	var branch string
	r.db.QueryRow("SELECT branch FROM agent_state WHERE agent = 'a2'").Scan(&branch)
	if branch != "story4" {
		t.Fatalf("branch: %q", branch)
	}
	if n, _ := r.pool.Adopt("a1", r.repo); n != 0 {
		t.Fatal("adopting twice adds nothing")
	}
	if got := r.take("a2"); got.Path != old || got.How != "held" || here.head(old) != "story4" {
		t.Fatalf("a2 resumes in its folder: %+v", got)
	}
}

func TestAFolderOutsideThePoolStaysTheAgentsOwn(t *testing.T) {
	r := newRig(t)
	r.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES('ann','IDLE',1,?)", r.repo)
	got := r.take("ann")
	if got.Path != r.repo || got.How != "own" || here.head(r.repo) != "main" {
		t.Fatalf("the repo's own checkout: %+v", got)
	}
	var n int
	r.db.QueryRow("SELECT COUNT(*) FROM worktree_folders").Scan(&n)
	if n != 0 {
		t.Fatal("no desk was made or taken")
	}
}

func TestAHeldDeskOnADetachedHeadKeepsTheBranchOnRecord(t *testing.T) {
	r := newRig(t)
	d := r.take("ann").Path
	r.git(d, "checkout", "-q", "--detach")
	if got := r.take("ann"); got.How != "held" || got.Branch != "ann-work" {
		t.Fatalf("%+v", got)
	}
	var branch string
	r.db.QueryRow("SELECT branch FROM agent_state WHERE agent = 'ann'").Scan(&branch)
	if branch != "ann-work" {
		t.Fatalf("branch on record: %q", branch)
	}
}

func TestAnAgentWithNoBranchOnRecordGetsTheOneItsKeyAlreadyHas(t *testing.T) {
	r := newRig(t)
	r.git(r.repo, "branch", "a7")
	os.WriteFile(filepath.Join(r.repo, "a.txt"), []byte("on main\n"), 0o644)
	if got := r.take("a7"); got.Branch != "a7" || here.head(got.Path) != "a7" {
		t.Fatalf("the agent's old branch is left behind: %+v", got)
	}
}

func TestAllDesksAreListedWhenNoRepoIsNamed(t *testing.T) {
	r := newRig(t)
	r.take("ann")
	all, err := List(r.db, "")
	if err != nil || len(all) != 1 {
		t.Fatalf("%v %v", all, err)
	}
}

func TestABranchNamedLikeTheWorkspaceGivesTheAgentANameGitCanMake(t *testing.T) {
	r := newRig(t)
	r.pool.Branch = func(agent string) string { return "team/" + agent }
	r.git(r.repo, "branch", "team")
	got := r.take("ann")
	if !strings.HasPrefix(got.Branch, "team-ann-") || len(got.Branch) != len("team-ann-")+6 || here.head(got.Path) != got.Branch {
		t.Fatalf("a branch named like the workspace is in the way: %+v", got)
	}
	var branch string
	r.db.QueryRow("SELECT branch FROM agent_state WHERE agent = 'ann'").Scan(&branch)
	if branch != got.Branch {
		t.Fatalf("on record: %q, took %q", branch, got.Branch)
	}
	// a folder of refs at the name blocks it too; a free name stays as it is
	r.git(r.repo, "branch", "team2/bob/old")
	r.pool.Branch = func(agent string) string { return "team2/" + agent }
	if b := r.take("bob"); !strings.HasPrefix(b.Branch, "team2-bob-") {
		t.Fatalf("refs under the name: %+v", b)
	}
	if c := r.take("cat"); c.Branch != "team2/cat" {
		t.Fatalf("a free name: %+v", c)
	}
}

func TestTheHashedBranchIsFoundAgainWithNoneOnRecord(t *testing.T) {
	r := newRig(t)
	r.pool.Branch = func(agent string) string { return "team/" + agent }
	r.git(r.repo, "branch", "team")
	first := r.take("ann")
	r.db.Exec("UPDATE agent_state SET branch = NULL WHERE agent = 'ann'")
	if again := r.take("ann"); again.Branch != first.Branch {
		t.Fatalf("took %q, then %q", first.Branch, again.Branch)
	}
}

// Its own folder in the middle of a rebase is taken as it is: no checkout moves its HEAD.
func TestAHeldFolderMidRebaseIsTakenAsItIs(t *testing.T) {
	r := newRig(t)
	d := r.take("ann").Path
	os.WriteFile(filepath.Join(d, "a.txt"), []byte("ann\n"), 0o644)
	r.git(d, "commit", "-q", "-am", "ann's")
	r.git(r.repo, "checkout", "-q", "-b", "other", "main")
	os.WriteFile(filepath.Join(r.repo, "a.txt"), []byte("other\n"), 0o644)
	r.git(r.repo, "commit", "-q", "-am", "other's")
	r.git(r.repo, "checkout", "-q", "main")
	if res := gitrun.Run(d, "rebase", "other"); res.RC == 0 {
		t.Fatal("the rebase was meant to stop on a conflict")
	}
	got := r.take("ann")
	if got.Path != d || got.How != "held" || got.Branch != "ann-work" || here.head(d) != "" {
		t.Fatalf("%+v, %q", got, here.head(d))
	}
}

// A new folder whose branch cannot be checked out (it is checked out in another folder) is taken away again, not left behind.
func TestANewFolderWhoseBranchCannotBeCheckedOutIsTakenAway(t *testing.T) {
	r := newRig(t)
	r.git(r.repo, "branch", "ann-work")
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	r.git(r.repo, "worktree", "add", "-q", elsewhere, "ann-work")
	r.db.Exec("INSERT INTO agent_state(agent, state, updated, branch) VALUES('ann','IDLE',1,'ann-work')")
	if _, why, err := r.pool.TakeFrom("ann", r.repo, ""); err != nil || why == "" {
		t.Fatalf("taken: %v %q", err, why)
	}
	if all, _ := List(r.db, r.repo); len(all) != 0 {
		t.Fatalf("left behind: %+v", all)
	}
	entries, _ := os.ReadDir(worktreepaths.Dir(r.repo))
	if len(entries) != 0 {
		t.Fatalf("folders left: %v", entries)
	}
}

// free is a desk let go as the shared pool did before each agent kept its own: detached, held by nobody, last used now.
func (r *rig) free(agent string) {
	r.t.Helper()
	var d string
	r.db.QueryRow("SELECT path FROM worktree_folders WHERE holder = ?", agent).Scan(&d)
	r.git(d, "checkout", "-q", "--detach")
	r.at++
	r.db.Exec("UPDATE worktree_folders SET holder = NULL, last_agent = ?, last_used = ? WHERE path = ?", agent, r.at, d)
}

// A folder that is no checkout of the repository (a home folder an agent was launched in) is not the agent's own: it is given a desk of
// the pool instead. Another checkout of the repository outside the pool still is.
func TestAFolderThatIsNoCheckoutOfTheRepoIsNotTheAgentsOwn(t *testing.T) {
	r := newRig(t)
	home := t.TempDir()
	if _, err := r.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES('ann','IDLE',1,?)", home); err != nil {
		t.Fatal(err)
	}
	got := r.take("ann")
	if got.How == "own" || got.Path == home || here.head(got.Path) == "" {
		t.Fatalf("a folder with no git was kept as the work folder: %+v", got)
	}
	var saved string
	if err := r.db.QueryRow("SELECT worktree FROM agent_state WHERE agent = 'ann'").Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if saved != got.Path {
		t.Fatalf("the home folder stays on record: %q, want %q", saved, got.Path)
	}

	elsewhere := filepath.Join(t.TempDir(), "side")
	if out, err := exec.Command("git", "-C", r.repo, "worktree", "add", "-b", "side", elsewhere).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := r.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES('bob','IDLE',1,?)", elsewhere); err != nil {
		t.Fatal(err)
	}
	if got := r.take("bob"); got.How != "own" {
		t.Fatalf("another checkout of the repo: %+v", got)
	}
}
