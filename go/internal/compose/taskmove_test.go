package compose

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/testgit"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type moveTestPlacer struct{}

func testMovePolicy(q db.Q) taskmove.Policy {
	return taskmove.Policy{DB: q, Self: "main", Known: func(string) (bool, error) { return true, nil },
		Offline: func(string) (string, bool) { return "", false },
		ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil },
		Takes:   func(string) hold.Reason { return hold.Reason{} }}
}

func (moveTestPlacer) PickFor(string, string) (string, error) { return "other", nil }
func (moveTestPlacer) HoldAgent(string, string) bool          { return true }
func (moveTestPlacer) Unhold(string)                          {}
func (moveTestPlacer) Picking(string) bool                    { return false }

func TestMoveReadsStartAfterTheMoveWasPrepared(t *testing.T) {
	const setCurrent = true
	ft := newFakeTerminals()
	p, lc, _, _ := wiredWith(t, ft)
	agent := teamtest.Key(t, p.home, "alice")
	repo := gitRepo(t)
	teamtest.Set(t, p.home, "alice", "repo", repo)
	dir, err := team.AccountConfigDir(p.home, teamtest.Account(t, p.home, "a1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetAccount(p.db, agent, "a1", "recorded"); err != nil {
		t.Fatal(err)
	}
	ft.started = sessionRecordIn(dir)
	task := heldTask(t, p.db, agent, "p1")
	if err := db.SetCurrentTask(p.db, agent, task, setCurrent); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE agent_state SET terminal = NULL, closed_at = NULL, resume_session = NULL WHERE agent = ?", agent); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE tasks SET device = 'main' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(p.db, p.home)
	registry.Self = "main"
	ports := &taskMovePorts{p: p, reg: registry, placer: moveTestPlacer{}}
	ports.policy = testMovePolicy(p.db)
	held := proposalwrites.HeldPorts{Alive: func(string) bool { return false }, Idle: func(string) bool { return true }, Close: func(string) (bool, string) { return true, "" }}
	p.held.Store(&held)
	var run func()
	mover := taskmove.Mover{DB: p.db, Ports: ports, Go: func(f func()) { run = f }}
	row, err := mover.Start(taskmove.Request{Task: task, Person: "p1", From: "main", To: "other", RequestID: "move"})
	if err != nil || run == nil {
		t.Fatalf("prepare: %v", err)
	}
	if said, err := lc.Manager.StartForWork(agent); err != nil || !strings.Contains(said, "started for work") {
		t.Fatalf("start: %q %v", said, err)
	}
	if _, err := db.AddEventAt(p.db, 1, agent, "task_begin", db.KV{K: "task_id", V: task}); err != nil {
		t.Fatal(err)
	}
	state, err := db.GetAgentState(p.db, agent)
	if err != nil || state == nil || state.Worktree.String == "" {
		t.Fatalf("worktree: %+v %v", state, err)
	}
	testgit.Run(t, state.Worktree.String, "commit", "--allow-empty", "-m", "new work")
	newHead := testRepoHead(t, state.Worktree.String)
	if err := os.Remove(filepath.Join(dir, "sessions", strconv.Itoa(os.Getpid())+".json")); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTerminal(p.db, agent, "", state.Worktree.String); err != nil {
		t.Fatal(err)
	}
	run()
	result, err := actions.Get(p.db, row.ID)
	if err != nil || result.State != actions.Done {
		t.Fatalf("move: %+v %v", result, err)
	}
	copy, err := workrefs.Previous(p.db, task, 1)
	if err != nil || copy.SHA != newHead {
		t.Fatalf("closed claim: %+v %v", copy, err)
	}
}

func TestMoveReadsWhetherTheTaskStartedOnItsSource(t *testing.T) {
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	task := heldTask(t, p.db, agent, "p1")
	const current = true
	if err := db.SetCurrentTask(p.db, agent, task, current); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE tasks SET device = 'main' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	ports := taskMovePorts{p: p, reg: &nodes.Registry{Self: "main", DB: p.db}}
	ports.policy = testMovePolicy(p.db)
	in := taskmove.Request{Task: task, Person: "p1", From: "main", To: "other"}
	plan, err := ports.Prepare(in)
	if err != nil {
		t.Fatal(err)
	}
	started, err := ports.startedSource(plan)
	if err != nil || started {
		t.Fatalf("not started: %+v %v", plan, err)
	}
	if _, err := db.AddEventAt(p.db, 1, agent, "task_begin", db.KV{K: "task_id", V: task}); err != nil {
		t.Fatal(err)
	}
	started, err = ports.startedSource(plan)
	if err != nil || !started {
		t.Fatalf("started: %+v %v", plan, err)
	}
	if _, err := p.db.Exec("UPDATE agent_state SET node = 'other' WHERE agent = ?", agent); err != nil {
		t.Fatal(err)
	}
	started, err = ports.startedSource(plan)
	if err != nil || started {
		t.Fatalf("started elsewhere: %+v %v", plan, err)
	}
	if _, err := p.db.Exec("UPDATE agent_state SET node = NULL WHERE agent = ?", agent); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(p.db, task); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(p.db, task, 0, "pinned", "/repo", 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(p.db, task, 0, "pinned", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	started, err = ports.startedSource(plan)
	if err != nil || started {
		t.Fatalf("previous pin still owed: %+v %v", plan, err)
	}
	if err := workrefs.Start(p.db, task, 1, agent, 3); err != nil {
		t.Fatal(err)
	}
	started, err = ports.startedSource(plan)
	if err != nil || !started {
		t.Fatalf("moved claim started: %+v %v", plan, err)
	}
}

func TestMoveCopiesStoppedLocalSession(t *testing.T) {
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	repo := gitRepo(t)
	teamtest.Set(t, p.home, "alice", "repo", repo)
	task := heldTask(t, p.db, agent, "p1")
	const current = true
	if err := db.SetCurrentTask(p.db, agent, task, current); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTerminal(p.db, agent, "", repo); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE tasks SET device = 'main' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	ports := taskMovePorts{p: p, reg: &nodes.Registry{Self: "main", DB: p.db}}
	ports.policy = testMovePolicy(p.db)
	plan, err := ports.Prepare(taskmove.Request{Task: task, Person: "p1", From: "main", To: "other"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ports.Pin(plan); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(p.db, task)
	if err != nil || row.SHA != "" {
		t.Fatalf("copied an older task's worktree: %+v %v", row, err)
	}
	if _, err := db.AddEventAt(p.db, 1, agent, "task_begin", db.KV{K: "task_id", V: task}); err != nil {
		t.Fatal(err)
	}
	if _, err := ports.Pin(plan); err != nil {
		t.Fatal(err)
	}
	row, err = workrefs.CurrentRow(p.db, task)
	if err != nil || row.SHA == "" {
		t.Fatalf("stopped session was not copied: %+v %v", row, err)
	}
}

func TestMoveRefusesEachRetryWhenLocalWorktreeCannotBeCopied(t *testing.T) {
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	repo := gitRepo(t)
	teamtest.Set(t, p.home, "alice", "repo", repo)
	task := heldTask(t, p.db, agent, "p1")
	const current = true
	if err := db.SetCurrentTask(p.db, agent, task, current); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTerminal(p.db, agent, "", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE tasks SET device = 'main' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEventAt(p.db, 1, agent, "task_begin", db.KV{K: "task_id", V: task}); err != nil {
		t.Fatal(err)
	}
	ports := taskMovePorts{p: p, reg: &nodes.Registry{Self: "main", DB: p.db}}
	plan := taskmove.Plan{Agent: agent, Move: taskwrites.DeviceMove{Task: task, From: "main", To: "other"}}
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := ports.Pin(plan); err == nil {
			t.Fatal("move accepted a worktree it could not copy")
		}
	}
}
