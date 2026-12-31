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
