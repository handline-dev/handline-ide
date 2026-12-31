package compose

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type heldMovePlacer struct {
	held   atomic.Bool
	onHold chan struct{}
}

func (*heldMovePlacer) Machine(string) string                           { return "" }
func (*heldMovePlacer) Automatic(string, int64, string) (string, error) { return "", nil }
func (*heldMovePlacer) PickFor(string, string) (string, error)          { return "other", nil }
func (*heldMovePlacer) PickForMove(string, string) (string, error)      { return "other", nil }
func (*heldMovePlacer) WorkspaceMoveWhy(string, string) (string, error) { return "", nil }
func (p *heldMovePlacer) HoldAgent(string, string) bool {
	p.held.Store(true)
	close(p.onHold)
	return true
}
func (p *heldMovePlacer) Unhold(string)     { p.held.Store(false) }
func (*heldMovePlacer) Picking(string) bool { return false }

type heldMoveSpawn struct {
	lifecycle.Spawner
	place            *heldMovePlacer
	entered, proceed chan struct{}
}

func (s heldMoveSpawn) StartIn(agent, folder, command string) (bool, string, error) {
	if s.place.held.Load() {
		close(s.entered)
		<-s.proceed
		return false, hold.Reason{Kind: hold.DeviceUnfit, Cause: "moving"}.Text(), nil
	}
	return s.Spawner.StartIn(agent, folder, command)
}

type blockedMoveDesk struct {
	entered, proceed chan struct{}
	node             string
	pinned           chan worktreepool.PinAt
}

func TestMoveDoesNotCloseAgentAfterTaskChangesHands(t *testing.T) {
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
	placer := &heldMovePlacer{onHold: make(chan struct{})}
	registry := nodes.New(p.db, p.home)
	registry.Self = "main"
	ports := &taskMovePorts{p: p, reg: registry, placer: placer}
	closed := false
	idleCalls := 0
	held := proposalwrites.HeldPorts{Alive: func(string) bool { return true }, Idle: func(string) bool {
		idleCalls++
		if idleCalls == 1 {
			if _, err := p.db.Exec("UPDATE tasks SET owner = 'a999' WHERE id = ?", task); err != nil {
				t.Fatal(err)
			}
			return false
		}
		return true
	}, Close: func(string) (bool, string) { closed = true; return true, "" }}
	p.held.Store(&held)
	plan := taskmove.Plan{Agent: agent, Move: taskwrites.DeviceMove{Task: task, Holder: agent, From: "main"}}
	release, err := ports.Drain(plan, func() error { return nil })
	if release != nil {
		release()
	}
	if err == nil || closed || placer.held.Load() {
		t.Fatalf("stale move: err %v, closed %v, held %v", err, closed, placer.held.Load())
	}
}

func (d *blockedMoveDesk) TakeAt(_, repo string, pin worktreepool.PinAt) (worktreepool.Taken, string, error) {
	if d.pinned != nil {
		d.pinned <- pin
	}
	close(d.entered)
	<-d.proceed
	return worktreepool.Taken{Path: repo, Repo: repo, Node: d.node}, "", nil
}
func (*blockedMoveDesk) TakeFrom(_, repo, _ string) (worktreepool.Taken, string, error) {
	return worktreepool.Taken{Path: repo, Repo: repo}, "", nil
}
func (*blockedMoveDesk) Missing(_, _ string) bool { return false }
func (*blockedMoveDesk) TakeBeside(_, _, _ string) (worktreepool.Taken, string, error) {
	return worktreepool.Taken{}, "", nil
}

func TestMoveWaitsForHeldTakeAtBeforePinning(t *testing.T) {
	const setCurrent = true
	for _, source := range []string{"main", "runner"} {
		for _, retry := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/retry=%v", source, retry), func(t *testing.T) {
				ft := newFakeTerminals()
				p, lc, _, _ := wiredWith(t, ft)
				agent := teamtest.Key(t, p.home, "alice")
				repo := gitRepo(t)
				sha := testRepoHead(t, repo)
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
				if _, err := p.db.Exec("UPDATE agent_state SET terminal = NULL, closed_at = NULL, resume_session = NULL, node = ? WHERE agent = ?", source, agent); err != nil {
					t.Fatal(err)
				}
				if _, err := p.db.Exec("UPDATE tasks SET device = ? WHERE id = ?", source, task); err != nil {
					t.Fatal(err)
				}
				if _, err := db.AddEventAt(p.db, 1, agent, "task_begin", db.KV{K: "task_id", V: task}); err != nil {
					t.Fatal(err)
				}
				if _, _, _, _, err := workrefs.Current(p.db, task); err != nil {
					t.Fatal(err)
				}
				if err := workrefs.NoteCopied(p.db, task, 0, sha, repo, 1); err != nil {
					t.Fatal(err)
				}
				if err := workrefs.Close(p.db, task, 0, sha, 2); err != nil {
					t.Fatal(err)
				}
				if _, err := p.db.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task); err != nil {
					t.Fatal(err)
				}
				desk := &blockedMoveDesk{entered: make(chan struct{}), proceed: make(chan struct{})}
				if source == "runner" {
					desk.node = source
				}
				lc.Manager.Desks = desk
				placer := &heldMovePlacer{onHold: make(chan struct{})}
				placementEntered, placementGo := make(chan struct{}), make(chan struct{})
				lc.Manager.Spawn = heldMoveSpawn{Spawner: lc.Manager.Spawn, place: placer, entered: placementEntered, proceed: placementGo}
				registry := nodes.New(p.db, p.home)
				registry.Self = "main"
				if source == "runner" {
					registry.Hear(source, runner.Beat{Wire: runner.WireStoppedWork}, time.Now())
				}
				ports := &taskMovePorts{p: p, reg: registry, placer: placer}
				var denied atomic.Bool
				ports.policy = taskmove.Policy{DB: p.db, Self: "main", Known: func(string) (bool, error) { return true, nil }, Offline: func(string) (string, bool) { return "", false }, ShareOf: func(string) (nodes.Share, error) {
					if denied.Load() {
						return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil
					}
					return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil
				}, Takes: func(string) hold.Reason { return hold.Reason{} }}
				held := proposalwrites.HeldPorts{Alive: func(string) bool { return false }, Idle: func(string) bool { return true }, Close: func(string) (bool, string) { return true, "" }}
				p.held.Store(&held)
				wakeDone := make(chan error, 1)
				go func() { _, err := lc.Manager.StartForWork(agent); wakeDone <- err }()
				<-desk.entered
				mover := taskmove.Mover{DB: p.db, Ports: ports}
				row, err := mover.Start(taskmove.Request{Task: task, Person: "p1", From: source, To: "other", RequestID: "move"})
				if err != nil {
					t.Fatal(err)
				}
				<-placer.onHold
				before, err := actions.Get(p.db, row.ID)
				if err != nil || before.State == actions.Done {
					t.Fatalf("move before wake: %+v %v", before, err)
				}
				denied.Store(retry)
				close(desk.proceed)
				<-placementEntered
				before, err = actions.Get(p.db, row.ID)
				if err != nil || before.State == actions.Done {
					t.Fatalf("move before wake returned: %+v %v", before, err)
				}
				close(placementGo)
				if err := <-wakeDone; err != nil {
					t.Fatal(err)
				}
				mover.Wait()
				result, err := actions.Get(p.db, row.ID)
				if retry {
					if err != nil || result.State != actions.Failed {
						t.Fatalf("failed move: %+v %v", result, err)
					}
					result, err = retryHeldMove(t, p, &mover, placer, &denied, task, source)
				}
				if err != nil || result.State != actions.Done {
					t.Fatalf("move: %+v %v", result, err)
				}
				pin, owed, err := workrefs.PinOwed(p.db, task)
				if err != nil || !owed || pin.SHA != sha {
					t.Fatalf("pin: %+v %v %v", pin, owed, err)
				}
				assertNextPinnedStart(t, lc, agent, sha)
			})
		}
	}
}

func testRepoHead(t *testing.T, repo string) string {
	t.Helper()
	head := gitrun.RunTimeout(repo, workbundle.Limit, "rev-parse", "HEAD")
	if head.RC != 0 {
		t.Fatalf("head: %s", head.Stderr)
	}
	return strings.TrimSpace(head.Stdout)
}

func retryHeldMove(t *testing.T, p *Parts, mover *taskmove.Mover, placer *heldMovePlacer, denied *atomic.Bool, task int64, source string) (actions.Row, error) {
	t.Helper()
	needed, err := workrefs.NeedsStart(p.db, task)
	if err != nil || !needed {
		t.Fatalf("held start: %v %v", needed, err)
	}
	denied.Store(false)
	placer.onHold = make(chan struct{})
	row, err := mover.Start(taskmove.Request{Task: task, Person: "p1", From: source, To: "other", RequestID: "retry"})
	if err != nil {
		t.Fatal(err)
	}
	mover.Wait()
	return actions.Get(p.db, row.ID)
}

func assertNextPinnedStart(t *testing.T, lc *Lifecycle, agent, sha string) {
	t.Helper()
	nextDesk := &blockedMoveDesk{entered: make(chan struct{}), proceed: make(chan struct{}), pinned: make(chan worktreepool.PinAt, 1)}
	close(nextDesk.proceed)
	lc.Manager.Desks = nextDesk
	said, err := lc.Manager.StartForWork(agent)
	if err != nil || !strings.Contains(said, "started for work") {
		t.Fatalf("next start: %q %v", said, err)
	}
	select {
	case got := <-nextDesk.pinned:
		if got.SHA != sha {
			t.Fatalf("next start pin: %+v", got)
		}
	default:
		t.Fatal("next start did not take the pin")
	}
}

func TestStoppedRunnerMoveRefusesEveryRetryWhenCopyCannotReachIt(t *testing.T) {
	const setCurrent = true
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	repo := gitRepo(t)
	teamtest.Set(t, p.home, "alice", "repo", repo)
	task := heldTask(t, p.db, agent, "p1")
	if err := db.SetCurrentTask(p.db, agent, task, setCurrent); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE agent_state SET node = 'runner', terminal = NULL WHERE agent = ?", agent); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE tasks SET device = 'runner' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEventAt(p.db, 1, agent, "task_begin", db.KV{K: "task_id", V: task}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(p.db, task); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(p.db, task, 0, "old", repo, 1); err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(p.db, p.home)
	registry.Self = "main"
	registry.Hear("runner", runner.Beat{Wire: runner.WireStoppedWork}, time.Now())
	ports := &taskMovePorts{p: p, reg: registry, placer: moveTestPlacer{}}
	ports.policy = testMovePolicy(p.db)
	held := proposalwrites.HeldPorts{Alive: func(string) bool { return false }, Idle: func(string) bool { return true }, Close: func(string) (bool, string) { return true, "" }}
	p.held.Store(&held)
	mover := taskmove.Mover{DB: p.db, Ports: ports}
	for _, request := range []string{"first", "retry"} {
		row, err := mover.Start(taskmove.Request{Task: task, Person: "p1", From: "runner", To: "other", RequestID: request})
		if err != nil {
			t.Fatal(err)
		}
		mover.Wait()
		result, err := actions.Get(p.db, row.ID)
		if err != nil || result.State != actions.Failed {
			t.Fatalf("move %s: %+v %v", request, result, err)
		}
		current, err := workrefs.CurrentRow(p.db, task)
		if err != nil || current.Claim != 0 || current.SHA != "old" {
			t.Fatalf("claim changed: %+v %v", current, err)
		}
	}
}
