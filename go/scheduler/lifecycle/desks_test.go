package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

// fakeDesks gives the desk give and, as the pool does, records it on the agent's row.
type fakeDesks struct {
	give, why   string
	asked       []string
	pinned      []worktreepool.PinAt
	node        string // the machine a pinned start lands on, "" the main computer
	editsFailed bool
	q           db.Q
}

func (f *fakeDesks) TakeAt(agent, repo string, pin worktreepool.PinAt) (worktreepool.Taken, string, error) {
	f.pinned = append(f.pinned, pin)
	t, why, err := f.TakeFrom(agent, repo, "")
	t.Repo, t.Node = repo, f.node
	t.EditsFailed = f.editsFailed
	return t, why, err
}

func (f *fakeDesks) TakeFrom(agent, repo, _ string) (worktreepool.Taken, string, error) {
	f.asked = append(f.asked, agent+"@"+repo)
	if f.why == "" && f.q != nil {
		if _, err := f.q.Exec("UPDATE agent_state SET worktree = ? WHERE agent = ?", f.give, agent); err != nil {
			return worktreepool.Taken{}, "", err
		}
	}
	return worktreepool.Taken{Path: f.give, How: "free"}, f.why, nil
}

func closedWithDesk(t *testing.T, give string) (*Manager, *fakeTerm, *fakeDesks) {
	t.Helper()
	m, d, tm := newManager(t)
	d.waitingMsg = "Here is your request."
	d.tookPrompt = true
	tm.launchOK = true
	desks := &fakeDesks{give: give, q: m.Q}
	m.Desks, m.Agents = desks, fakeAgents{repo: "/repo"}
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	db.AddEvent(m.Q, "a", "Stop")
	return m, tm, desks
}

func TestAWakeBackInItsOwnDeskResumesItsSession(t *testing.T) {
	m, tm, desks := closedWithDesk(t, "/wt")
	ok, said, err := m.WakeAgent("a", WakeOpts{Force: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if len(desks.asked) != 1 || desks.asked[0] != "a@/repo" || len(tm.relaunched) != 1 || !strings.HasSuffix(tm.relaunched[0], "-- --resume sess-1") {
		t.Fatalf("asked %v, relaunched %v", desks.asked, tm.relaunched)
	}
}

func TestAWakeWithNoDeskToTakeSaysWhyAndLaunchesNothing(t *testing.T) {
	m, tm, desks := closedWithDesk(t, "")
	desks.why = "could not check out a-work"
	ok, said, _ := m.WakeAgent("a", WakeOpts{Force: true})
	if ok || !strings.Contains(said, "no worktree to start in - could not check out a-work") || len(tm.relaunched) != 0 {
		t.Fatalf("%v %q %v", ok, said, tm.relaunched)
	}
}

func wakePromptText(t *testing.T, m *Manager) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.Home, "wake", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A failed resume takes the record and starts fresh at once: it never waits for, nor asks for, a note.
func TestAFailedResumeStartsFreshAtOnce(t *testing.T) {
	m, tm, _ := closedWithDesk(t, "/wt")
	tm.failResume = true
	h := &recordingHandoff{fakeHandoff: fakeHandoff{}, q: m.Q}
	m.Handoff = h
	if ok, said, err := m.WakeAgent("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if n := len(tm.relaunched); n != 2 || strings.Contains(tm.relaunched[1], "--resume") || strings.Join(h.calls, ",") != "record" {
		t.Fatalf("a resume then one fresh start: %v, %q", tm.relaunched, h.calls)
	}
	if got := wakePromptText(t, m); !strings.HasPrefix(got, "Your session could not be resumed, so this is a fresh one. Your handoff is in your system prompt above.") {
		t.Fatalf("%q", got)
	}
}

func TestAMoveSaysWhyItMoved(t *testing.T) {
	m, _, _ := newManager(t)
	got, _ := m.WakePrompt("a", false, WakePromptIn{MovedTo: "beta", MoveWhy: "Your prompt cache had expired"})
	want := "Your prompt cache had expired, so this session was started on beta."
	if !strings.HasPrefix(got, want) {
		t.Fatalf("%q", got)
	}
}

// With the worktree deleted while it slept (the setting) and its pane closed, a closed agent is still woken, resuming: the wake makes
// the folder again at its path. A recorded folder the pool does not hold for it is no worktree to wake in.
func TestAClosedAgentWhoseWorktreeWasDeletedWhileItSleptIsWokenAndResumes(t *testing.T) {
	m, _, desks := closedWithDesk(t, "/gone/a-1a2b3c")
	m.Q.Exec("UPDATE agent_state SET terminal = NULL, worktree = '/gone/a-1a2b3c' WHERE agent = 'a'")
	sp := m.Spawn.(*fakeSpawn)
	sp.gone, sp.ok = map[string]bool{"/gone/a-1a2b3c": true}, true
	row, _ := db.GetAgentState(m.Q, "a")
	if m.ResumableWithoutTerminal(row) {
		t.Fatal("a folder the pool does not hold for it")
	}
	m.Q.Exec("INSERT INTO worktree_folders(path, repo, holder, last_used) VALUES('/gone/a-1a2b3c', '/repo', 'a', 0)")
	if !m.ResumableWithoutTerminal(row) {
		t.Fatal("its own folder, deleted while it slept, is not woken")
	}
	ok, said, err := m.WakeAgent("a", WakeOpts{Force: true})
	if err != nil || !ok || len(desks.asked) != 1 || len(sp.cmds) != 1 || !strings.Contains(sp.cmds[0], "--resume sess-1") ||
		sp.startedIn[0] != "a@/gone/a-1a2b3c" {
		t.Fatalf("%v %q %v; asked %v, started %v %v", ok, said, err, desks.asked, sp.startedIn, sp.cmds)
	}
}

func (f *fakeDesks) Missing(_, _ string) bool { return false }

func (f *fakeDesks) TakeBeside(agent, repo, _ string) (worktreepool.Taken, string, error) {
	f.asked = append(f.asked, agent+"@"+repo+" beside")
	return worktreepool.Taken{}, "", nil
}

// An agent of a workspace with several folders gets its own desk in each other git folder, on its main desk's branch name, and its
// launch gives those desks beside its own (a plain folder as it is), with each repository's .git writable in the sandbox.
func TestAnAgentGetsItsOwnDeskInEachOtherGitFolderOfItsWorkspace(t *testing.T) {
	r := newLaunchRig(t)
	real := func(p string) string { r, _ := filepath.EvalSymlinks(p); return r } // the pool keeps a folder by its real path
	app, _ := repoWithOrigin(t)
	server, _ := repoWithOrigin(t)
	app, server, notes := real(app), real(server), real(t.TempDir())
	if _, err := r.l.Q.Exec("UPDATE workspaces SET folder = ?, added_folders = ? WHERE name = 'ann'",
		app, `["`+server+`","`+notes+`"]`); err != nil {
		t.Fatal(err)
	}
	s := &Spawns{Q: r.l.Q, Host: &fakeHost{handle: "t7"}, Launch: fakeLaunch{}, Delivery: upDelivery{up: true}, Roster: r.l.Roster}
	s.Desks = &worktreepool.Pool{DB: r.l.Q,
		Base:   func(g gitrun.Git, repo, _ string) (string, string, error) { return PickBase(g, repo, "main") },
		Branch: func(agent string) string { return agent + "-work" }}
	ok, said, err := s.SpawnWith("ann", app, SpawnOpts{})
	if !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	desk := team.DeskIn(r.l.Q, "ann", server)
	if filepath.Dir(desk) != worktreepaths.Dir(server) || !strings.Contains(said, "made "+desk) {
		t.Fatalf("its own desk of the server: %q, said %q", desk, said)
	}
	if b := gitrun.Run(desk, "symbolic-ref", "--short", "HEAD").Stdout; strings.TrimSpace(b) != "ann-work" {
		t.Fatalf("on its main desk's branch name: %q", b)
	}
	if strings.Contains(said, "no desk of its own") {
		t.Fatalf("a plain folder is no failure: %q", said)
	}
	if got := r.l.Roster.OtherDesks("ann", nil); !slices.Equal(got, []string{desk, notes}) {
		t.Fatalf("the desk in place of the shared checkout, the plain folder as it is: %v", got)
	}
	allow := r.l.SandboxAllowWrite("ann")
	if !slices.Contains(allow, filepath.Join(app, ".git")) || !slices.Contains(allow, filepath.Join(server, ".git")) || len(allow) != 2 {
		t.Fatalf("each repository's .git: %v", allow)
	}
}

// An added folder that is not there is passed over: no git runs for it, the session is neither given it nor told of it, the log says so
// once, and it is taken again once it is back.
func TestAnAddedFolderThatIsGoneIsPassedOverUntilItIsBack(t *testing.T) {
	r := newLaunchRig(t)
	real := func(p string) string { r, _ := filepath.EvalSymlinks(p); return r }
	app, _ := repoWithOrigin(t)
	app = real(app)
	gone := filepath.Join(real(t.TempDir()), "tours")
	if _, err := r.l.Q.Exec("UPDATE workspaces SET folder = ?, added_folders = ? WHERE name = 'ann'", app, `["`+gone+`"]`); err != nil {
		t.Fatal(err)
	}
	var logged []string
	pool := &worktreepool.Pool{DB: r.l.Q,
		Base:   func(g gitrun.Git, repo, _ string) (string, string, error) { return PickBase(g, repo, "main") },
		Branch: func(agent string) string { return agent + "-work" },
		Log:    func(format string, a ...any) { logged = append(logged, fmt.Sprintf(format, a...)) }}
	r.l.Ports.FolderMissing = pool.Missing
	s := &Spawns{Q: r.l.Q, Host: &fakeHost{handle: "t7"}, Launch: fakeLaunch{}, Delivery: upDelivery{up: true}, Roster: r.l.Roster, Desks: pool}
	for range 2 {
		ok, said, err := s.SpawnWith("ann", app, SpawnOpts{})
		if !ok || err != nil || strings.Contains(said, gone) {
			t.Fatalf("%v %q %v", ok, said, err)
		}
		if dirs := r.l.otherDesks("ann"); len(dirs) != 0 {
			t.Fatalf("given a folder that is not there: %v", dirs)
		}
	}
	if len(logged) != 1 || !strings.Contains(logged[0], gone) {
		t.Fatalf("said once: %q", logged)
	}
	back, _ := repoWithOrigin(t)
	if err := os.Rename(back, gone); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := s.SpawnWith("ann", app, SpawnOpts{}); !ok || err != nil {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if desk := team.DeskIn(r.l.Q, "ann", gone); desk == "" || !slices.Equal(r.l.otherDesks("ann"), []string{desk}) {
		t.Fatalf("its desk there again: %q %v", desk, r.l.otherDesks("ann"))
	}
}

// The agent's own folder gone, it waits; unless where it works is a repository by itself, or the workspace's folder is only unreadable.
func TestItsOwnFolderGoneHoldsAnAgentOnlyWhenNothingElseIsItsRepository(t *testing.T) {
	r := newLaunchRig(t)
	gone := filepath.Join(t.TempDir(), "app")
	if _, err := r.l.Q.Exec("UPDATE workspaces SET folder = ? WHERE name = 'ann'", gone); err != nil {
		t.Fatal(err)
	}
	ann := teamtest.Key(t, r.l.Home, "ann")
	held := GoneFolder(r.l.Roster)
	if got := held(ann); got != gone {
		t.Fatalf("%q", got)
	}
	clone, _ := repoWithOrigin(t)
	check(sessionstate.Terminal(r.l.Q, ann, "", clone))
	if got := held(ann); got != "" {
		t.Fatalf("its own clone works: %q", got)
	}
}

// A wake whose task has a branch that has not reached this machine waits after its desk is taken and gives the start back; when the branch
// is there the wake goes on.
func TestAWakeWaitsForTheBranchOfItsTaskAndGivesItsStartBack(t *testing.T) {
	m, tm, _ := closedWithDesk(t, "/wt")
	d := m.Delivery.(*fakeDelivery)
	d.branchWait = "T7's branch is being brought to Air"
	ok1, said, err := m.WakeAgent("a", WakeOpts{Force: true})
	if err != nil || ok1 || said != d.branchWait || len(tm.relaunched) != 0 {
		t.Fatalf("the wake went on without the branch: %v %q %v %v", ok1, said, err, tm.relaunched)
	}
	d.branchWait = ""
	if ok2, said, err := m.WakeAgent("a", WakeOpts{Force: true}); err != nil || !ok2 {
		t.Fatalf("the wake did not go on with the branch there: %v %q %v", ok2, said, err)
	}
}

// A person's wake, or a restart, goes on though the head task's branch is not there: its prompt leaves the task out.
func TestAPersonsWakeAndARestartGoOnWithTheBranchHeld(t *testing.T) {
	for name, o := range map[string]WakeOpts{"a person's wake": {Force: true, Person: true}, "a restart": {Force: true, RestartedBy: "p1"}} {
		m, _, _ := closedWithDesk(t, "/wt")
		m.Delivery.(*fakeDelivery).branchWait = "T7's branch is being brought to Air"
		if ok1, said, err := m.WakeAgent("a", o); err != nil || !ok1 {
			t.Fatalf("%s did not go on: %v %q %v", name, ok1, said, err)
		}
	}
}
