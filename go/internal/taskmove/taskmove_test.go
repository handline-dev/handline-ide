package taskmove

import (
	"database/sql"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

func seedAgent(t *testing.T, q *sql.DB) {
	t.Helper()
	if _, err := q.Exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'work', '/work', 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'worker', 'p1', 1)"); err != nil {
		t.Fatal(err)
	}
}

type testPorts struct {
	entered chan struct{}
	finish  chan struct{}
	drains  atomic.Int64
	denied  atomic.Bool
	commits atomic.Int64
}

func (p *testPorts) Prepare(in Request) (Plan, error) {
	return Plan{Agent: "a1", Move: taskwrites.DeviceMove{Task: in.Task, Person: in.Person, From: in.From, To: in.To, Holder: "a1"}}, nil
}
func (p *testPorts) Drain(_ Plan, pin func() error) (func(), error) {
	p.drains.Add(1)
	close(p.entered)
	<-p.finish
	return func() {}, pin()
}
func (*testPorts) Pin(Plan) (string, string, error) { return "Moved.", "", nil }
func (p *testPorts) CheckTarget(Plan) error {
	if p.denied.Load() {
		return errors.New("the machine is no longer shared with you")
	}
	return nil
}
func (*testPorts) Teller() taskwrites.Teller             { return nil }
func (p *testPorts) Committed(Plan)                      { p.commits.Add(1) }
func (*testPorts) Aborted(Plan, error)                   {}
func (*testPorts) Finished(Plan, taskwrites.DeviceMoved) {}
func (*testPorts) Started(Plan) bool                     { return true }
func (*testPorts) WillStart(Plan) bool                   { return true }

func TestMoveResendsAndConcurrentPressesDoNotDrainTwice(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	_, err = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	ports := &testPorts{entered: make(chan struct{}), finish: make(chan struct{})}
	m := &Mover{DB: q, Ports: ports}
	in := Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"}
	first, err := m.Start(in)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-ports.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the drain did not start")
	}
	retry, err := m.Start(in)
	if err != nil || retry.ID != first.ID {
		t.Fatalf("retry: %+v %v", retry, err)
	}
	other := in
	other.Task = 2
	_, err = m.Start(other)
	assertMoveRefusal(t, err, "the request id belongs to another task move")
	in.RequestID = "two"
	_, err = m.Start(in)
	assertMoveRefusal(t, err, "the task is moving already")
	close(ports.finish)
	m.Wait()
	row, err := actions.Get(q, first.ID)
	if err != nil || row.State != actions.Done || ports.drains.Load() != 1 || ports.commits.Load() != 1 {
		t.Fatalf("action: %+v, drains %d, error %v", row, ports.drains.Load(), err)
	}
	var device string
	if err := q.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "new" {
		t.Fatalf("task device: %q %v", device, err)
	}
}

func assertMoveRefusal(t *testing.T, err error, reason string) {
	t.Helper()
	var refused *rpc.Error
	if !errors.As(err, &refused) || refused.Code != "refused" || refused.Data["gate"] != "state" || refused.Message != reason || refused.Data["reason"] != reason {
		t.Fatalf("refusal %q: %v", reason, err)
	}
}

func TestRestartFailsAnUnfinishedMoveWithoutChangingTheTask(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	_, err = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')")
	if err != nil {
		t.Fatal(err)
	}
	row, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "one", "draining", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.FailRunning(q, 2); err != nil {
		t.Fatal(err)
	}
	row, err = actions.Get(q, row.ID)
	if err != nil || row.State != actions.Failed {
		t.Fatalf("action: %+v %v", row, err)
	}
	var device string
	var claim int64
	if err := q.QueryRow("SELECT device, claim FROM tasks WHERE id = 1").Scan(&device, &claim); err != nil || device != "old" || claim != 0 {
		t.Fatalf("task changed during restart: %q %d %v", device, claim, err)
	}
}

func TestARevokedTargetFailsTheActionWithoutMovingTheTask(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	_, err = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	ports := &testPorts{entered: make(chan struct{}), finish: make(chan struct{})}
	m := &Mover{DB: q, Ports: ports}
	row, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-ports.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the drain did not start")
	}
	ports.denied.Store(true)
	close(ports.finish)
	m.Wait()
	row, err = actions.Get(q, row.ID)
	if err != nil || row.State != actions.Failed {
		t.Fatalf("action: %+v %v", row, err)
	}
	if ports.commits.Load() != 0 {
		t.Fatal("a refused move was reported committed")
	}
	var device string
	if err := q.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "old" {
		t.Fatalf("task moved after access was revoked: %q %v", device, err)
	}
}

// asOwner and asMember are the caller's role as MoveNow and Cancel take it.
const asOwner, asMember = true, false

type startedPorts struct {
	testPorts
	up atomic.Bool
}

func (p *startedPorts) Started(Plan) bool { return p.up.Load() }

func openMoveBoard(t *testing.T) *sql.DB {
	t.Helper()
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	return q
}

// A placed move stays running at starting until its new session is up, and is found as the move of its claim meanwhile.
func TestAPlacedMoveStaysAtStartingUntilTheNewSessionIsUp(t *testing.T) {
	q := openMoveBoard(t)
	ports := &startedPorts{testPorts: testPorts{entered: make(chan struct{}), finish: make(chan struct{})}}
	startPoll = time.Millisecond
	m := &Mover{DB: q, Ports: ports}
	row, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"})
	if err != nil {
		t.Fatal(err)
	}
	<-ports.entered
	close(ports.finish)
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		if got, _ := actions.Get(q, row.ID); got.Stage == "starting" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	got, _ := actions.Get(q, row.ID)
	if got.State != actions.Running || got.Stage != "starting" {
		t.Fatalf("action: %+v", got)
	}
	if found, ok, err := actions.TaskMoveForClaim(q, 1, 0); err != nil || !ok || found.ID != row.ID {
		t.Fatalf("the move of the claim is not found while starting: %+v %v %v", found, ok, err)
	}
	ports.up.Store(true)
	m.Wait()
	if got, _ = actions.Get(q, row.ID); got.State != actions.Done {
		t.Fatalf("action: %+v", got)
	}
}

// Move now and Cancel pressed together on a move that waits settle at once: one wins, and the other is refused.
func TestMoveNowAndCancelPressedTogetherHaveOneWinner(t *testing.T) {
	for range 20 {
		q := openMoveBoard(t)
		ports := &testPorts{entered: make(chan struct{}), finish: make(chan struct{})}
		m := &Mover{DB: q, Ports: ports}
		row, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"})
		if err != nil {
			t.Fatal(err)
		}
		<-ports.entered
		var nowErr, cancelErr error
		done := make(chan struct{}, 2)
		go func() { nowErr = m.MoveNow(q, 1, "", "p1", asMember, nil); done <- struct{}{} }()
		go func() { cancelErr = m.Cancel(q, 1, "", "p1", asMember); done <- struct{}{} }()
		<-done
		<-done
		if (nowErr == nil) == (cancelErr == nil) {
			t.Fatalf("now %v, cancel %v: exactly one must win", nowErr, cancelErr)
		}
		got, _ := actions.Get(q, row.ID)
		if nowErr == nil && (got.State != actions.Running || got.Stage != "stopping") || cancelErr == nil && got.State != actions.Cancelled {
			t.Fatalf("action after now %v, cancel %v: %+v", nowErr, cancelErr, got)
		}
		close(ports.finish)
		m.Wait()
		var device string
		if err := q.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil {
			t.Fatal(err)
		}
		if cancelErr == nil && device != "old" {
			t.Fatalf("a cancelled move placed the task on %q", device)
		}
	}
}

// An agent's move is found by the agent whether it carries a task (task_move) or none (agent_device_move), and an agent with no move is refused.
func TestAnAgentsMoveIsFoundWhicheverKindItIs(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	if err := m.Cancel(q, 0, "a1", "p1", asMember); err == nil {
		t.Fatal("an agent with no move under way was not refused")
	}
	for _, c := range []struct{ kind, subject string }{{actions.KindTaskMove, "t1"}, {actions.KindAgentDeviceMove, "a1"}} {
		row, _, err := actions.Begin(q, c.kind, c.subject, "r-"+c.kind, "wait", map[string]any{"agent": "a1", "person": "p1"}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.MoveNow(q, 0, "a1", "p1", asMember, nil); err != nil {
			t.Fatalf("%s: %v", c.kind, err)
		}
		if got, _ := actions.Get(q, row.ID); got.Stage != "stopping" {
			t.Fatalf("%s: %+v", c.kind, got)
		}
		if err := m.Cancel(q, 0, "a1", "p1", asMember); err == nil {
			t.Fatalf("%s: a move that is stopping was cancelled", c.kind)
		}
		if _, err := actions.End(q, row.ID, actions.Done, "", 2); err != nil {
			t.Fatal(err)
		}
	}
}

// An agent's waiting device move and a move of the task it holds are not run side by side: the second is refused at the call.
func TestAnAgentIsMovedOnceAtATimeWhicheverKindOfMove(t *testing.T) {
	q := openMoveBoard(t)
	ports := &testPorts{entered: make(chan struct{}), finish: make(chan struct{})}
	m := &Mover{DB: q, Ports: ports}
	if _, _, err := actions.Begin(q, actions.KindAgentDeviceMove, "a1", "agent-move", "wait", map[string]any{"agent": "a1"}, 1); err != nil {
		t.Fatal(err)
	}
	_, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "task-move"})
	assertMoveRefusal(t, err, "The agent is moving already.")
	if ports.drains.Load() != 0 {
		t.Fatal("the refused move drained")
	}
}

// Only the person who began a move, or an owner, can say Now or Cancel of it.
func TestOnlyTheMovesPersonOrAnOwnerChangesIt(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	if _, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "one", "wait", map[string]any{"agent": "a1", "person": "p1"}, 1); err != nil {
		t.Fatal(err)
	}
	if err := m.Cancel(q, 1, "", "p2", asMember); err == nil {
		t.Fatal("another person cancelled the move")
	}
	if err := m.MoveNow(q, 1, "", "p2", asOwner, nil); err != nil {
		t.Fatalf("an owner: %v", err)
	}
}

// Passed takes a move at stopping to copying only once its handoff is done: a Move now that came after the wait looked is told back.
func TestPassedWaitsForTheHandoffOfAMoveNowSaidLate(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	row, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "one", "wait", map[string]any{"person": "p1"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	plan := Plan{Action: row.ID}
	if err := m.MoveNow(q, 1, "", "p1", asMember, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Passed(plan, NotHandedOff); !errors.Is(err, ErrNowLate) {
		t.Fatalf("passed without the handoff: %v", err)
	}
	if err := m.Passed(plan, HandedOff); err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(q, row.ID); got.Stage != "copying" {
		t.Fatalf("action: %+v", got)
	}
}

func TestMoveNowStillStopsTheTurnAfterReplan(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	row, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "one", "wait", map[string]any{"person": "p1"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	var busy atomic.Bool
	busy.Store(true)
	var pressed, asked atomic.Bool
	interrupt := func(agent string) error {
		if agent != "a2" {
			t.Errorf("interrupted %s", agent)
		}
		pressed.Store(true)
		busy.Store(false)
		return nil
	}
	if err := m.MoveNow(q, 1, "", "p1", asMember, interrupt); err != nil {
		t.Fatal(err)
	}
	plan := Plan{Action: row.ID, Agent: "a1"}
	if err := m.Passed(plan, HandedOff); err != nil {
		t.Fatal(err)
	}
	plan.Agent = "a2" // the original task changed before the source closed
	d := Drainer{
		Picking: func(string) bool { return false }, Alive: func(string) bool { return true },
		Idle: func(string) bool { return !busy.Load() }, Control: m.Control,
		Note: func(string) bool { asked.Store(true); return false }, Pause: time.Millisecond,
	}
	var note noteState
	if err := d.waitForTurn(plan, time.Millisecond, func() bool { return false }, func() bool { return false }, &note); err != nil {
		t.Fatal(err)
	}
	if !pressed.Load() || !asked.Load() || !note.done {
		t.Fatalf("pressed %v, asked %v, done %v", pressed.Load(), asked.Load(), note.done)
	}
}

type replanPorts struct {
	testPorts
	prepares   atomic.Int64
	seenAction atomic.Int64
	seenStart  atomic.Bool
}

type replanNowPorts struct {
	replanPorts
	mover          *Mover
	pressed, asked atomic.Bool
}

func (p *replanNowPorts) Prepare(in Request) (Plan, error) {
	plan, err := p.replanPorts.Prepare(in)
	if p.prepares.Load() > 1 {
		plan.Agent = "a2"
	}
	return plan, err
}

func (p *replanNowPorts) Drain(plan Plan, _ func() error) (func(), error) {
	if p.prepares.Load() == 1 {
		if err := p.mover.Passed(plan, HandedOff); err != nil {
			return nil, err
		}
		return func() {}, ErrChanged
	}
	var busy atomic.Bool
	busy.Store(true)
	d := Drainer{Picking: func(string) bool { return false }, Alive: func(string) bool { return true },
		Idle: func(string) bool { return !busy.Load() }, Control: func(plan Plan) Control {
			control := p.mover.Control(plan)
			if control.Now {
				control.Interrupt = func(string) error { p.pressed.Store(true); busy.Store(false); return nil }
			}
			return control
		}, Note: func(string) bool { p.asked.Store(true); return false }, Pause: time.Millisecond}
	var note noteState
	deadline := time.Now().Add(time.Second)
	if err := d.waitForTurn(plan, time.Millisecond, func() bool { return time.Now().After(deadline) }, func() bool { return false }, &note); err != nil {
		return nil, err
	}
	return nil, errors.New("replan observed")
}

func TestMoveNowReplanStopsTheNewHoldersTurn(t *testing.T) {
	q := openMoveBoard(t)
	ports := &replanNowPorts{}
	m := &Mover{DB: q, Ports: ports, Go: func(run func()) { run() }}
	ports.mover = m
	_, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one", Now: true})
	if err != nil {
		t.Fatal(err)
	}
	if ports.prepares.Load() != 2 || !ports.pressed.Load() || !ports.asked.Load() {
		t.Fatalf("prepares %d, pressed %v, asked %v", ports.prepares.Load(), ports.pressed.Load(), ports.asked.Load())
	}
}

func (p *replanPorts) Prepare(in Request) (Plan, error) {
	p.prepares.Add(1)
	plan, _ := p.testPorts.Prepare(in)
	plan.LongWait = true
	return plan, nil
}
func (p *replanPorts) Drain(plan Plan, pin func() error) (func(), error) {
	if p.prepares.Load() == 1 {
		return func() {}, ErrChanged // the turn waited out changed the task: planned again
	}
	p.seenAction.Store(plan.Action)
	p.seenStart.Store(plan.Starting)
	return func() {}, pin()
}

// A move planned again after the turn it waited out keeps its action and its starting stage.
func TestAReplannedMoveKeepsItsActionAndStarting(t *testing.T) {
	q := openMoveBoard(t)
	ports := &replanPorts{testPorts: testPorts{entered: make(chan struct{}), finish: make(chan struct{})}}
	startPoll = time.Millisecond
	m := &Mover{DB: q, Ports: ports}
	row, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"})
	if err != nil {
		t.Fatal(err)
	}
	m.Wait()
	if ports.prepares.Load() != 2 || ports.seenAction.Load() != row.ID || !ports.seenStart.Load() {
		t.Fatalf("prepares %d, action %d (want %d), starting %v", ports.prepares.Load(), ports.seenAction.Load(), row.ID, ports.seenStart.Load())
	}
}

// A seat that is moving itself is refused another move: a replan or a takeover that hands it one is turned away the same way as a call.
func TestOtherMoveRefusesASeatThatIsMoving(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	if _, _, err := actions.Begin(q, actions.KindAgentDeviceMove, "a2", "seat-move", "wait", map[string]any{"agent": "a2"}, 1); err != nil {
		t.Fatal(err)
	}
	assertMoveRefusal(t, m.otherMove(q, "a2", actions.KindTaskMove, "t1"), "The agent is moving already.")
	if err := m.otherMove(q, "a2", actions.KindAgentDeviceMove, "a2"); err != nil {
		t.Fatalf("its own move: %v", err)
	}
	if err := m.otherMove(q, "a3", actions.KindTaskMove, "t1"); err != nil {
		t.Fatalf("an agent that is not moving: %v", err)
	}
}

// A move is cancellable (action.cancel) only while it waits for the turn: Move now and passing the wait both take that away.
func TestAMoveIsCancellableOnlyWhileItWaits(t *testing.T) {
	q := openMoveBoard(t)
	ports := &testPorts{entered: make(chan struct{}), finish: make(chan struct{})}
	m := &Mover{DB: q, Ports: ports}
	row, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"})
	if err != nil {
		t.Fatal(err)
	}
	<-ports.entered
	if got, _ := actions.Get(q, row.ID); !got.Cancellable {
		t.Fatalf("a waiting move is not cancellable: %+v", got)
	}
	if err := m.MoveNow(q, 1, "", "p1", asMember, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(q, row.ID); got.Cancellable {
		t.Fatalf("a stopping move is cancellable: %+v", got)
	}
	close(ports.finish)
	m.Wait()
}

type handoverPorts struct {
	replanPorts
	next string
}

func (p *handoverPorts) Prepare(in Request) (Plan, error) {
	plan, err := p.replanPorts.Prepare(in)
	if p.prepares.Load() > 1 {
		plan.Agent = p.next // the turn waited out gave the task to another seat
	}
	return plan, err
}

// A replanned move whose task went to another seat is about that seat from then on: it is found by it, and a seat that moves already
// refuses it.
func TestAReplannedMoveIsAboutItsNewHolder(t *testing.T) {
	q := openMoveBoard(t)
	ports := &handoverPorts{replanPorts: replanPorts{testPorts: testPorts{entered: make(chan struct{}), finish: make(chan struct{})}}, next: "a2"}
	startPoll = time.Millisecond
	m := &Mover{DB: q, Ports: ports}
	row, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"})
	if err != nil {
		t.Fatal(err)
	}
	m.Wait()
	got, _ := actions.Get(q, row.ID)
	if got.Facts["holder"] != "a2" || got.Facts["agent"] != "a1" {
		t.Fatalf("the action is about %v, asked of %v: %+v", got.Facts["holder"], got.Facts["agent"], got)
	}
	if _, err := m.runningMove(q, 0, "a1"); err == nil {
		t.Fatal("the agent the move was asked of is still found by it after the task went to another seat")
	}
	if again, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one", Agent: "a1"}); err != nil || again.ID != row.ID {
		t.Fatalf("a resend of the request after the replan: %+v %v", again, err)
	}

	q2 := openMoveBoard(t)
	if _, _, err := actions.Begin(q2, actions.KindAgentDeviceMove, "a2", "seat", "wait", map[string]any{"agent": "a2"}, 1); err != nil {
		t.Fatal(err)
	}
	ports2 := &handoverPorts{replanPorts: replanPorts{testPorts: testPorts{entered: make(chan struct{}), finish: make(chan struct{})}}, next: "a2"}
	m2 := &Mover{DB: q2, Ports: ports2}
	row2, err := m2.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "two"})
	if err != nil {
		t.Fatal(err)
	}
	m2.Wait()
	if got, _ := actions.Get(q2, row2.ID); got.State != actions.Failed {
		t.Fatalf("a move handed to a seat that moves already went on: %+v", got)
	}
}

// Move now said in a transaction that does not commit changes nothing: the request result and the transition stand or fall together.
func TestMoveNowInARolledBackTransactionLeavesTheMoveWaiting(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	row, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "one", "wait", map[string]any{"agent": "a1", "person": "p1"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := m.MoveNow(tx, 1, "", "p1", asMember, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(q, row.ID); got.Stage != "wait" {
		t.Fatalf("the transition outlived its transaction: %+v", got)
	}
	if err := m.MoveNow(q, 1, "", "p1", asMember, nil); err != nil {
		t.Fatalf("the resend: %v", err)
	}
}

// action.cancel cancels the action it names, not another one of the same agent, and only for its person or an owner while it waits.
func TestCancelRowEndsTheActionItNames(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	facts := map[string]any{"agent": "a1", "person": "p1"}
	task, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "one", "wait", facts, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.CancelRow(q, task, "p2", asMember); err == nil {
		t.Fatal("another person cancelled it")
	}
	if err := m.CancelRow(q, task, "p2", asOwner); err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(q, task.ID); got.State != actions.Cancelled {
		t.Fatalf("action: %+v", got)
	}
	if err := m.CancelRow(q, task, "p1", asMember); err == nil {
		t.Fatal("an ended move was cancelled again")
	}
}

// A cancel of an action that ended, with another move of the same task begun since, ends nothing: it names the old row.
func TestCancelRowLeavesALaterMoveOfTheSameTaskAlone(t *testing.T) {
	q := openMoveBoard(t)
	m := &Mover{DB: q, Ports: &testPorts{}}
	facts := map[string]any{"agent": "a1", "person": "p1"}
	old, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "one", "wait", facts, 1, actions.Cancellable())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.End(q, old.ID, actions.Done, "", 2); err != nil {
		t.Fatal(err)
	}
	later, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "two", "wait", facts, 3, actions.Cancellable())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.CancelRow(q, old, "p1", asMember); err == nil {
		t.Fatal("the cancel of an ended action was accepted")
	}
	if got, _ := actions.Get(q, later.ID); got.State != actions.Running || got.Stage != "wait" {
		t.Fatalf("the later move was touched: %+v", got)
	}
}

type takesTaskPorts struct{ replanPorts }

func (p *takesTaskPorts) Prepare(in Request) (Plan, error) {
	plan, err := p.replanPorts.Prepare(in)
	plan.Move.Task = 0 // the agent's own move, asked while it held no task
	if p.prepares.Load() > 1 {
		plan.Move.Task = 1 // the turn waited out took a task
	}
	return plan, err
}

// An agent's waiting move that is planned again because its turn took a task is turned away when that task is moving already: two moves
// never place one task.
func TestAnAgentMoveThatTakesAMovingTaskFails(t *testing.T) {
	q := openMoveBoard(t)
	if _, _, err := actions.Begin(q, actions.KindTaskMove, "t1", "task-move", "wait", map[string]any{"agent": "a2", "holder": "a2", "person": "p1"}, 1); err != nil {
		t.Fatal(err)
	}
	ports := &takesTaskPorts{replanPorts{testPorts: testPorts{entered: make(chan struct{}), finish: make(chan struct{})}}}
	startPoll = time.Millisecond
	m := &Mover{DB: q, Ports: ports}
	row, err := m.Start(Request{Agent: "a1", Person: "p1", From: "old", To: "new", RequestID: "agent-move"})
	if err != nil {
		t.Fatal(err)
	}
	m.Wait()
	if got, _ := actions.Get(q, row.ID); got.State != actions.Failed {
		t.Fatalf("a move that took a moving task went on: %+v", got)
	}
	if ports.commits.Load() != 0 {
		t.Fatal("the task was placed by both moves")
	}
}
