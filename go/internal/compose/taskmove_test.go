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
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/testgit"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type moveTestPlacer struct{}

func testMovePolicy(q db.Q) taskmove.Policy {
	return taskmove.Policy{DB: q, Self: "main", Known: func(string) (bool, error) { return true, nil },
		Offline: func(string) (string, bool) { return "", false },
		ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil },
		Takes:   func(string) hold.Reason { return hold.Reason{} }}
}

func (moveTestPlacer) Machine(string) string                           { return "" }
func (moveTestPlacer) Automatic(string, int64, string) (string, error) { return "", nil }
func (moveTestPlacer) PickFor(string, string) (string, error)          { return "other", nil }
func (moveTestPlacer) PickForMove(string, string) (string, error)      { return "other", nil }
func (moveTestPlacer) WorkspaceMoveWhy(string, string) (string, error) { return "", nil }
func (moveTestPlacer) HoldAgent(string, string) bool                   { return true }
func (moveTestPlacer) Unhold(string)                                   {}
func (moveTestPlacer) Picking(string) bool                             { return false }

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
	held := proposalwrites.HeldPorts{Alive: func(string) bool { return false }, Idle: func(string) bool { return true }}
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
	if err := sessionstate.Terminal(p.db, agent, "", state.Worktree.String); err != nil {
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

func TestWaitingMoveUsesItsRecordedCopyAndRefusesAnUnreachableReport(t *testing.T) {
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	task := heldTask(t, p.db, agent, "p1")
	repo := gitRepo(t)
	recorded := testRepoHead(t, repo)
	testgit.Run(t, repo, "commit", "--allow-empty", "-m", "other task")
	if testRepoHead(t, repo) == recorded {
		t.Fatal("the other task did not advance its worktree")
	}
	if _, _, _, _, err := workrefs.Current(p.db, task); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(p.db, task, 0, recorded, repo, 1); err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(p.db, p.home)
	registry.Self = "main"
	ports := taskMovePorts{p: p, reg: registry}
	plan := taskmove.Plan{Agent: agent, Waiting: true, Move: taskwrites.DeviceMove{Task: task, From: "runner", To: "other", Claim: 0}}
	note, err := ports.pinWaiting(plan)
	if err != nil || !strings.Contains(note, "Uncommitted edits stay") {
		t.Fatalf("recorded copy: %q %v", note, err)
	}
	if err := workrefs.NoteReported(p.db, task, 0, "runner", agent, "folder", "newer"); err != nil {
		t.Fatal(err)
	}
	if _, err := ports.pinWaiting(plan); err == nil || !strings.Contains(err.Error(), "direct link") {
		t.Fatalf("unreachable report: %v", err)
	}
	row, err := workrefs.CurrentRow(p.db, task)
	if err != nil || row.SHA != recorded {
		t.Fatalf("copy changed: %+v %v", row, err)
	}
}

func TestWaitingMoveReadsAClaimReportFromThePreviousHolder(t *testing.T) {
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	task := heldTask(t, p.db, agent, "p1")
	if _, _, _, _, err := workrefs.Current(p.db, task); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(p.db, task, 0, "runner", "previous-holder", "folder", "sha"); err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(p.db, p.home)
	registry.Self = "main"
	registry.Link("runner", &rpc.Conn{Door: "direct"})
	ports := taskMovePorts{p: p, reg: registry}
	plan := taskmove.Plan{Agent: agent, Waiting: true, Move: taskwrites.DeviceMove{Task: task, From: "runner"}}
	row, err := ports.remoteSource(plan)
	if err != nil || row.ReportedAgent != "previous-holder" {
		t.Fatalf("claim report %+v: %v", row, err)
	}
	plan.Waiting = false
	if _, err := ports.remoteSource(plan); err == nil {
		t.Fatal("a running move accepted another holder's session")
	}
}

func TestSendingAWaitingTaskLeavesTheOriginalAgentAlone(t *testing.T) {
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	current := heldTask(t, p.db, agent, "p1")
	const held = true
	if err := db.SetCurrentTask(p.db, agent, current, held); err != nil {
		t.Fatal(err)
	}
	waiting, err := db.NewTask(p.db, "waiting work", agent, "p1", 0, db.DefaultPriority, "report", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetTaskQueued(p.db, waiting, "p1"); err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(p.db, p.home)
	registry.Self = "main"
	ports := &taskMovePorts{p: p, reg: registry, placer: moveTestPlacer{}}
	ports.policy = testMovePolicy(p.db)
	mover := taskmove.Mover{DB: p.db, Ports: ports, Go: func(run func()) { run() }}
	action, err := mover.Start(taskmove.Request{Task: waiting, Person: "p1", To: "other", RequestID: "move-waiting"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := actions.Get(p.db, action.ID)
	if err != nil || result.State != actions.Done {
		t.Fatalf("action %+v: %v", result, err)
	}
	if got, _, err := db.CurrentTask(p.db, agent); err != nil || got != current {
		t.Fatalf("original agent current %d: %v", got, err)
	}
	task, err := db.GetTask(p.db, waiting)
	if err != nil || task.Acting == agent || task.Device.String != "other" || task.DeviceBy.String != "p1" {
		t.Fatalf("waiting task %+v: %v", task, err)
	}
	released, err := db.NewTask(p.db, "released work", agent, "p1", 0, db.DefaultPriority, "report", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetTaskQueued(p.db, released, "p1"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTaskDevice(p.db, released, "runner"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(p.db, released); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(p.db, released, 0, "runner", agent, "folder", "newer"); err != nil {
		t.Fatal(err)
	}
	action, err = mover.Start(taskmove.Request{Task: released, Person: "p1", From: "runner", To: "other", RequestID: "move-unreachable"})
	if err != nil {
		t.Fatal(err)
	}
	result, err = actions.Get(p.db, action.ID)
	if err != nil || result.State != actions.Failed {
		t.Fatalf("unreachable action %+v: %v", result, err)
	}
	task, err = db.GetTask(p.db, released)
	if err != nil || task.Acting != agent || task.Device.String != "runner" || task.Claim != 0 {
		t.Fatalf("failed task changed %+v: %v", task, err)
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
	if err := sessionstate.Terminal(p.db, agent, "", repo); err != nil {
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
	if _, _, err := ports.Pin(plan); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(p.db, task)
	if err != nil || row.SHA != "" {
		t.Fatalf("copied an older task's worktree: %+v %v", row, err)
	}
	if _, err := db.AddEventAt(p.db, 1, agent, "task_begin", db.KV{K: "task_id", V: task}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ports.Pin(plan); err != nil {
		t.Fatal(err)
	}
	row, err = workrefs.CurrentRow(p.db, task)
	if err != nil || row.SHA == "" {
		t.Fatalf("stopped session was not copied: %+v %v", row, err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pending"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	const started = true
	status, sha := ports.snapshotEdits(plan, started)
	if sha != "" || !strings.Contains(status, "stay") {
		t.Fatalf("old target should not receive edits: %q %q", status, sha)
	}
	plan.Move.To = "main" // Exercise the local source without a remote peer.
	status, sha = ports.snapshotEdits(plan, started)
	ref := workrefs.EditsRef(task, plan.Move.Claim)
	if sha == "" || !strings.Contains(status, "came along") || gitrun.Run(repo, "rev-parse", "--verify", ref).Stdout == "" {
		t.Fatalf("snapshot %q %q", status, sha)
	}
	plan.Move.Edits = sha
	ports.Aborted(plan, nil)
	if gitrun.Run(repo, "show-ref", "--verify", "--quiet", ref).RC == 0 {
		t.Fatal("aborted move kept the edits ref")
	}
	if err := os.WriteFile(filepath.Join(repo, "pending"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, newer := ports.snapshotEdits(plan, started)
	if newer == "" || newer == sha {
		t.Fatalf("retry kept the old snapshot: %q", newer)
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
	if err := sessionstate.Terminal(p.db, agent, "", t.TempDir()); err != nil {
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
		if _, _, err := ports.Pin(plan); err == nil {
			t.Fatal("move accepted a worktree it could not copy")
		}
	}
}
