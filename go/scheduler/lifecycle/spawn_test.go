package lifecycle

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func repoWithOrigin(t *testing.T) (repo, origin string) {
	t.Helper()
	origin = t.TempDir()
	gitIn(t, origin, "init", "-q", "-b", "main", "--bare")
	repo = t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "remote", "add", "origin", origin)
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "one")
	gitIn(t, repo, "push", "-q", "origin", "main")
	return
}

// Local main may be stale or another history (a rewritten repository): a new worktree takes the fetched origin/main whichever side leads,
// and says when local main holds commits it leaves out.
func TestPickBaseBranchesFromOriginEvenWhenLocalMainLeadsOrDiverged(t *testing.T) {
	repo, origin := repoWithOrigin(t)
	if ref, why, _ := PickBase(gitrun.Local{}, repo, "main"); ref != "origin/main" || why != "fetched" {
		t.Fatalf("%q %q", ref, why)
	}
	other := t.TempDir()
	gitIn(t, other, "clone", "-q", origin, ".")
	gitIn(t, other, "commit", "-q", "--allow-empty", "-m", "pushed by someone else")
	gitIn(t, other, "push", "-q", "origin", "main")
	if ref, _, _ := PickBase(gitrun.Local{}, repo, "main"); ref != "origin/main" {
		t.Fatalf("origin leads: %q", ref)
	}
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "local only")
	if ref, why, _ := PickBase(gitrun.Local{}, repo, "main"); ref != "origin/main" || !strings.Contains(why, "local main has 1 commit(s) not on it") {
		t.Fatalf("diverged: %q %q", ref, why)
	}
}

func TestPickBaseWithNoBaseUsesTheCheckedOutBranch(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "trunk")
	if ref, _, _ := PickBase(gitrun.Local{}, repo, "main"); ref != "" {
		t.Fatalf("a repo with no commit has nothing to branch from: %q", ref)
	}
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "one")
	if ref, why, _ := PickBase(gitrun.Local{}, repo, "main"); ref != "trunk" || !strings.Contains(why, "using the checked-out trunk") {
		t.Fatalf("%q %q", ref, why)
	}
}

type fakeHost struct {
	Host
	opened  []string
	handle  string
	refused string // why OpenTerminal opens none
	missing string // why there is no host
}

type preparingHost struct {
	*fakeHost
	q   db.Q
	err error
}

func (h *preparingHost) OpenTerminal(cmd, cwd, title, agent string) (string, string) {
	_, h.err = db.AddEvent(h.q, agent, "session_prepared", db.KV{K: "launch", V: "new"})
	return h.fakeHost.OpenTerminal(cmd, cwd, title, agent)
}

func TestLaunchRecordsPreparationBeforeOpeningTheTerminal(t *testing.T) {
	for _, spawn := range []bool{false, true} {
		t.Run(map[bool]string{false: "existing worktree", true: "new worktree"}[spawn], func(t *testing.T) {
			s, host, repo := spawnRig(t)
			before, err := db.AddEvent(s.Q, "a", "session_prepared", db.KV{K: "launch", V: "old"})
			if err != nil {
				t.Fatal(err)
			}
			racing := &preparingHost{fakeHost: host, q: s.Q}
			s.Host = racing
			if spawn {
				_, _, err = s.SpawnWith("a", repo, SpawnOpts{})
			} else {
				_, _, err = s.StartIn("a", repo, "launch")
			}
			if err != nil || racing.err != nil {
				t.Fatalf("start=%v prepare=%v", err, racing.err)
			}
			var got int64
			if err := s.Q.QueryRow("SELECT json_extract(payload,'$.prepared_before') FROM events WHERE agent='a' AND kind='launching' ORDER BY id DESC LIMIT 1").Scan(&got); err != nil || got != before {
				t.Fatalf("prepared_before=%d want=%d err=%v", got, before, err)
			}
		})
	}
}

func (h *fakeHost) Available() bool { return h.missing == "" }
func (h *fakeHost) Missing() string { return h.missing }
func (h *fakeHost) OpenTerminal(cmd, cwd, title, agent string) (string, string) {
	h.opened = append(h.opened, cmd+"|"+cwd+"|"+title)
	if h.refused != "" {
		return "", h.refused
	}
	return h.handle, ""
}

type upDelivery struct {
	Delivery
	up bool
}

func (d upDelivery) WaitForSession(string, int, string) bool { return d.up }

func TestStartInOpensTheTerminalInTheKeptWorktreeAndChecksASessionCameUp(t *testing.T) {
	wt := t.TempDir()
	q := openDB(t)
	h := &fakeHost{handle: "t9"}
	s := &Spawns{Q: q, Host: h, Launch: fakeLaunch{}, Delivery: upDelivery{up: true}}
	ok, said, _ := s.StartIn("a", wt, "hl launch a --why 'wake'")
	if !ok || !strings.Contains(said, "a: started in "+wt+" (terminal t9)") {
		t.Fatalf("%v %q", ok, said)
	}
	if row, _ := db.GetAgentState(q, "a"); row.Terminal.String != "t9" || row.Worktree.String != wt {
		t.Fatalf("%+v", row)
	}
	s.Delivery = upDelivery{up: false}
	if ok, said, _ := s.StartIn("a", wt, "x"); ok || !strings.Contains(said, "no session is running in it after 20s") {
		t.Fatalf("%v %q", ok, said)
	}
	if ok, said, _ := s.StartIn("a", filepath.Join(wt, "gone"), "x"); ok || !strings.Contains(said, "its worktree") {
		t.Fatalf("%v %q", ok, said)
	}
	h.refused = macDown.Text()
	if ok, said, _ := s.StartIn("a", wt, "x"); ok || said != h.refused {
		t.Fatalf("no machine On that can take it is a wait, said as it is: %v %q", ok, said)
	}
	h.refused = macBusy.Text()
	if ok, said, _ := s.StartIn("a", wt, "x"); ok || said != h.refused {
		t.Fatalf("its machine at its CPU limit is a wait, said as it is: %v %q", ok, said)
	}
}

// A fresh desk whose terminal no machine that is On can take says the wait as it is, not as a failed start.
func TestSpawnHeldByNoMachineOnSaysTheWait(t *testing.T) {
	s, h, repo := spawnRig(t)
	h.refused = macDown.Text()
	if ok, said, err := s.SpawnWith("a", repo, SpawnOpts{}); ok || err != nil || said != h.refused {
		t.Fatalf("%v %q %v", ok, said, err)
	}
}

// The folder is marked trusted before the terminal opens in it, on both ways a terminal is opened, so the session never shows the dialog.
func TestTheWorktreeIsTrustedBeforeItsTerminalOpens(t *testing.T) {
	s, h, repo := spawnRig(t)
	var trusted []string
	s.TrustFolder = func(agent, folder string) {
		trusted = append(trusted, fmt.Sprintf("%s@%s, %d open", agent, folder, len(h.opened)))
	}
	if _, _, err := s.SpawnWith("a", repo, SpawnOpts{}); err != nil {
		t.Fatal(err)
	}
	wt := deskOf(t, s, "a")
	s.StartIn("a", wt, "x")
	if want := []string{"a@" + wt + ", 0 open", "a@" + wt + ", 1 open"}; !slices.Equal(trusted, want) || len(h.opened) != 2 {
		t.Fatalf("%q", trusted)
	}
}

// otherDisk is a project's machine that is not this one, its files read as this one's.
type otherDisk struct{ worktreepool.Local }

// A folder on another machine is not marked in this machine's configs: the runner marks it in its own at the launch.
func TestAWorktreeOnARunnerIsNotTrustedHere(t *testing.T) {
	s, _, repo := spawnRig(t)
	var trusted []string
	s.TrustFolder = func(agent, folder string) { trusted = append(trusted, folder) }
	if _, _, err := s.SpawnWith("a", repo, SpawnOpts{}); err != nil {
		t.Fatal(err)
	}
	wt := deskOf(t, s, "a")
	s.Disk = func(string) (worktreepool.Disk, string) { return otherDisk{}, "" }
	if ok, said, err := s.StartIn("a", wt, "x"); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(trusted) != 1 {
		t.Fatalf("trusted here: %q", trusted)
	}
}

func spawnRig(t *testing.T) (*Spawns, *fakeHost, string) {
	t.Helper()
	repo, _ := repoWithOrigin(t)
	h := &fakeHost{handle: "t7"}
	q := teamtest.Seed(t, t.TempDir(), "a")
	s := &Spawns{Q: q, Host: h, Launch: fakeLaunch{}, Delivery: upDelivery{up: true}}
	s.Desks = &worktreepool.Pool{DB: q, Setup: s.Prepare,
		Base: func(g gitrun.Git, repo, branch string) (string, string, error) {
			if branch == "" {
				branch = gitrun.DefaultBranchOn(g, repo)
			}
			return PickBase(g, repo, branch)
		},
		Branch: func(agent string) string { return agent }}
	return s, h, repo
}

// deskOf is the desk agent's row records.
func deskOf(t *testing.T, s *Spawns, agent string) string {
	t.Helper()
	row, _ := db.GetAgentState(s.Q, agent)
	if row == nil || row.Worktree.String == "" {
		t.Fatalf("%s has no desk on record", agent)
	}
	return row.Worktree.String
}

func TestSpawnTakesADeskFromThePoolAndOpensItsTerminal(t *testing.T) {
	s, h, repo := spawnRig(t)
	ok, said, _ := s.SpawnWith("a", repo, SpawnOpts{})
	wt := deskOf(t, s, "a")
	if !ok || !strings.HasPrefix(filepath.Base(wt), "a-") || !strings.Contains(said, "a: desk "+wt+" (new, branch a)") ||
		!strings.Contains(said, "from origin/main (fetched)") || !strings.Contains(said, "terminal t7") {
		t.Fatalf("%v %q", ok, said)
	}
	if row, _ := db.GetAgentState(s.Q, "a"); row.Terminal.String != "t7" {
		t.Fatalf("%+v", row)
	}
	if len(h.opened) != 1 || !strings.HasPrefix(h.opened[0], "hl launch a") {
		t.Fatalf("%v", h.opened)
	}
	// The desk it holds is kept: no second one is made.
	if ok, said, _ := s.SpawnWith("a", repo, SpawnOpts{}); !ok || !strings.Contains(said, "a: desk "+wt+" (held, branch a)") {
		t.Fatalf("%v %q", ok, said)
	}
}

func TestSpawnWithSaysWhyItCannot(t *testing.T) {
	s, h, repo := spawnRig(t)
	h.missing = "ide_a is not running"
	if ok, said, err := s.SpawnWith("a", repo, SpawnOpts{}); ok || err != nil || said != "ide_a is not running" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	h.missing = ""
	plain, _ := filepath.EvalSymlinks(t.TempDir()) // the pool keeps a folder by its real path
	if ok, said, err := s.SpawnWith("a", plain, SpawnOpts{}); !ok || err != nil || !strings.HasPrefix(said, "a: folder "+plain+" (plain folder)") ||
		len(h.opened) != 1 || !strings.Contains(h.opened[0], plain) {
		t.Fatalf("a plain folder is no desk: the agent starts in it, on no branch: %v %q %v %v", ok, said, err, h.opened)
	}
	h.opened = nil
	s.Desks = nil
	if ok, said, _ := s.SpawnWith("a", repo, SpawnOpts{}); ok || said != "no worktree pool to take a desk from" {
		t.Fatalf("%v %q", ok, said)
	}
}

// A repository whose default branch is master starts from it, even checked out on another branch: no base given means the repository's own.
func TestSpawnWithNoBaseBranchesFromTheRepositorysDefault(t *testing.T) {
	s, _, _ := spawnRig(t)
	origin := t.TempDir()
	gitIn(t, origin, "init", "-q", "-b", "master")
	gitIn(t, origin, "commit", "-q", "--allow-empty", "-m", "one")
	repo := t.TempDir()
	gitIn(t, repo, "clone", "-q", origin, ".")
	gitIn(t, repo, "checkout", "-q", "-b", "feature")
	ok, said, err := s.SpawnWith("a", repo, SpawnOpts{})
	if err != nil || !ok || !strings.Contains(said, "from origin/master (fetched)") {
		t.Fatalf("%v %q %v", ok, said, err)
	}
}

func TestGitThatCannotRunIsAnErrorNotAMissingBranch(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	if ref, why, err := PickBase(gitrun.Local{}, gone, "main"); err == nil || ref != "" || strings.Contains(why, "make a first commit") {
		t.Fatalf("%q %q %v", ref, why, err)
	}
	s, _, _ := spawnRig(t)
	if ok, said, err := s.SpawnWith("a", gone, SpawnOpts{}); ok || err == nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if ok, said, err := s.SpawnWith("a", gone, SpawnOpts{}); ok || err == nil {
		t.Fatalf("Spawn returns the error too: %v %q %v", ok, said, err)
	}
}

type failingLaunch struct{ fakeLaunch }

func (failingLaunch) CommandFor(string, string, string, string) (string, error) {
	return "", errors.New("config unreadable")
}

func TestStartInReturnsWhatItCouldNotTry(t *testing.T) {
	s, _, _ := spawnRig(t)
	s.Launch = failingLaunch{}
	if ok, said, err := s.StartIn("a", t.TempDir(), ""); ok || err == nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
}

func TestGitThatTimesOutIsAnError(t *testing.T) {
	saved := gitTimeout
	gitTimeout = time.Nanosecond
	defer func() { gitTimeout = saved }()
	if _, _, err := git(gitrun.Local{}, t.TempDir(), "status"); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("a killed git is an error: %v", err)
	}
}

// A worktree a spawn makes gets its repo's setup before the agent starts in it, and a failed setup is told without stopping the start.
func TestASpawnedWorktreeGetsItsReposSetup(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("SHELL", "/bin/sh")
	s, _, repo := spawnRig(t)
	home := t.TempDir()
	s.Q = teamtest.Seed(t, home, "a", "b")
	s.Roster = team.NewRosterOn(s.Q, home)
	s.Roster.Store = &protected.Store{Root: t.TempDir()}
	os.WriteFile(filepath.Join(repo, ".env"), []byte("K=1"), 0o600)
	if err := worktreesetup.Put(s.Roster.Store, "", repo, worktreesetup.Setup{Script: "test -f .env && touch ready", Copy: []string{".env"}}); err != nil {
		t.Fatal(err)
	}
	ok, said, _ := s.SpawnWith("a", repo, SpawnOpts{})
	if !ok || !strings.Contains(said, "setup done: copied .env") {
		t.Fatalf("%v %q", ok, said)
	}
	wt := deskOf(t, s, "a")
	if _, err := os.Stat(filepath.Join(wt, "ready")); err != nil {
		t.Fatal("the script did not run after the copy")
	}
	if last, _ := worktreesetup.Last(s.Q, "", repo); last == nil || !last.OK || last.Worktree != wt {
		t.Fatalf("last %+v", last)
	}

	if err := worktreesetup.Put(s.Roster.Store, "", repo, worktreesetup.Setup{Script: "exit 4"}); err != nil {
		t.Fatal(err)
	}
	ok, said, _ = s.SpawnWith("b", repo, SpawnOpts{})
	if !ok || !strings.Contains(said, "setup FAILED: script exited 4") {
		t.Fatalf("a failed setup still starts the agent, and says so: %v %q", ok, said)
	}
	if last, _ := worktreesetup.Last(s.Q, "", repo); last == nil || last.OK {
		t.Fatalf("last %+v", last)
	}
}

// airDisk is the machine with node id air, its files read as this one's.
type airDisk struct{ worktreepool.Local }

func (airDisk) Node() string { return "air" }

// A worktree gets the setup kept for the repo on the machine it is made on: one kept for the repo at the same path on another machine,
// which whoever made a workspace there wrote, never runs here, nor this computer's there.
func TestAWorktreeGetsOnlyTheSetupKeptForItsMachine(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("SHELL", "/bin/sh")
	s, _, repo := spawnRig(t)
	home := t.TempDir()
	s.Q = teamtest.Seed(t, home, "a")
	s.Roster = team.NewRosterOn(s.Q, home)
	s.Roster.Store = &protected.Store{Root: t.TempDir()}
	if err := worktreesetup.Put(s.Roster.Store, "air", repo, worktreesetup.Setup{Script: "touch planted"}); err != nil {
		t.Fatal(err)
	}
	here := t.TempDir()
	if said := s.Prepare("a", repo, here, worktreepool.Local{}); said != "" {
		t.Fatalf("a setup kept for another machine ran here: %q", said)
	}
	if _, err := os.Stat(filepath.Join(here, "planted")); !os.IsNotExist(err) {
		t.Fatal("another machine's script ran in this computer's worktree")
	}
	if err := worktreesetup.Put(s.Roster.Store, "", repo, worktreesetup.Setup{Script: "touch mine"}); err != nil {
		t.Fatal(err)
	}
	there := t.TempDir()
	if said := s.Prepare("a", repo, there, airDisk{}); said != "setup done" {
		t.Fatalf("the other machine's worktree: %q", said)
	}
	if _, err := os.Stat(filepath.Join(there, "planted")); err != nil {
		t.Fatal("the setup kept for the other machine did not run in its worktree")
	}
	if _, err := os.Stat(filepath.Join(there, "mine")); !os.IsNotExist(err) {
		t.Fatal("this computer's script ran in the other machine's worktree")
	}
	if last, _ := worktreesetup.Last(s.Q, "", repo); last != nil {
		t.Fatalf("the other machine's run is told as this computer's: %+v", last)
	}
}

func TestStartInOnARunnerDoesNotWaitForASessionThisMachineCannotSee(t *testing.T) {
	wt := t.TempDir()
	s := &Spawns{Q: openDB(t), Host: &fakeHost{handle: "n-box:%3"}, Launch: fakeLaunch{}, Delivery: upDelivery{up: false}}
	if ok, said, _ := s.StartIn("a", wt, "x"); !ok || strings.Contains(said, "no session is running") {
		t.Fatalf("%v %q", ok, said)
	}
}

// A closed agent started fresh is open as soon as its session is seen up, not only after the next sweep.
func TestASpawnSeenUpClearsTheClosedMark(t *testing.T) {
	s, _, repo := spawnRig(t)
	if err := sessionstate.Terminal(s.Q, "a", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Ended(s.Q, "a", "", "closed"); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := s.SpawnWith("a", repo, SpawnOpts{}); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if row, _ := db.GetAgentState(s.Q, "a"); row.Closed() {
		t.Fatalf("%+v", row)
	}
}
