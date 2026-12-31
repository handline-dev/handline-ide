package taskmove

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

const taskCurrent = true

func TestRunningTaskUsesItsSessionDeviceWithoutPinning(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("UPDATE agent_state SET terminal = 'pane' WHERE agent = 'a1'"); err != nil {
		t.Fatal(err)
	}
	p := Policy{DB: q, Self: "main", PickFor: func(string, string) (string, error) { return "", nil },
		Offline: func(string) (string, bool) { return "", false }, Known: func(string) (bool, error) { return true, nil },
		ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil },
		Takes:   func(string) hold.Reason { return hold.Reason{} }}
	request := Request{Task: 1, Person: "p1", From: "main", To: "other"}
	plan, err := p.Prepare(request)
	if err != nil || !plan.Move.FromSession {
		t.Fatalf("session move %+v: %v", plan, err)
	}
	places, err := p.ListPlaces(1, "p1", nil)
	if err != nil || !places.CanMove {
		t.Fatalf("places %+v: %v", places, err)
	}
	request.Person = "p2"
	if _, err := p.Prepare(request); err == nil {
		t.Fatal("another person moved an online task")
	}
	request.Person = "p1"
	p.WorkspaceWhy = func(string, string) (string, error) { return "workspace has no remote", nil }
	if _, err := p.Prepare(request); err == nil || !strings.Contains(err.Error(), "no remote") {
		t.Fatalf("uncopyable workspace: %v", err)
	}
	places, err = p.ListPlaces(1, "p1", nil)
	if err != nil || len(places.Places) != 1 || places.Places[0].UnavailableReason == nil || *places.Places[0].UnavailableReason != "No copy of the workspace" {
		t.Fatalf("uncopyable places %+v: %v", places, err)
	}
	p.WorkspaceWhy = nil
	p.PickMove = func(string, string) (string, error) { return "other", nil }
	request.To = "shared"
	if plan, err := p.Prepare(request); err != nil || plan.Move.To != "other" {
		t.Fatalf("shared move %+v: %v", plan, err)
	}
	request.To = "other"
	if _, err := q.Exec("UPDATE agent_state SET node = 'changed' WHERE agent = 'a1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Prepare(request); err == nil {
		t.Fatal("stale session device was accepted")
	}
}

func TestPolicyUsesTheCurrentHolderAndTheTakersMachineAccess(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)"); err != nil {
		t.Fatal(err)
	}
	seedAgent(t, q)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	offline := false
	p := Policy{DB: q, PickFor: func(_, person string) (string, error) {
		if person != "p2" {
			t.Fatalf("picked for %q", person)
		}
		return "shared", nil
	}, Offline: func(string) (string, bool) { return "old", offline }, Known: func(string) (bool, error) { return true, nil },
		ShareOf: func(node string) (nodes.Share, error) {
			if node == "private" {
				return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
			}
			return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil
		}, Takes: func(string) hold.Reason { return hold.Reason{} }}
	in := Request{Task: 1, Person: "p2", From: "old", To: "shared"}
	_, err = p.Prepare(in)
	assertMoveRefusal(t, err, "Change device can move another person's task only when its device is offline.")
	offline = true
	plan, err := p.Prepare(in)
	if err != nil || plan.Move.To != "shared" || !plan.SourceOffline {
		t.Fatalf("takeover: %+v %v", plan, err)
	}
	in.To = "private"
	if _, err := p.Prepare(in); err == nil {
		t.Fatal("another person's private machine was accepted")
	}
	in.Person, in.To = "p1", "this"
	in.CallerNode = "private"
	if _, err := p.Prepare(in); err != nil {
		t.Fatalf("the owner's private machine was refused: %v", err)
	}
	p.RunWhy = func(_, _, _ string) (string, error) { return "Not logged in", nil }
	if _, err := p.Prepare(in); err != nil {
		t.Fatalf("a running move must keep its existing login wait behavior: %v", err)
	}
	in.From = "stale"
	if _, err := p.Prepare(in); err == nil {
		t.Fatal("a stale source was accepted")
	}
	if _, err := q.Exec("UPDATE tasks SET owner = 'gate' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	in.From = "old"
	if _, err := p.Prepare(in); err == nil {
		t.Fatal("a task without an agent holder was accepted")
	}
}

func TestWaitingTaskOfAPersonsSeatIsSerialInMoveAndPlaces(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)"); err != nil {
		t.Fatal(err)
	}
	seat, err := team.SeatFor(q, "a1", "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'current', ?, 'p2', 1, 'p2'), (2, 'waiting', ?, 'p2', 2, 'p2')", seat, seat); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, seat, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	p := teamMachines(q, "p2")
	if _, err := p.Prepare(Request{Task: 2, Person: "p2", To: "target"}); err == nil || !strings.Contains(err.Error(), personSeatSerial) {
		t.Fatalf("move: %v", err)
	}
	if _, err := p.Prepare(Request{Task: 2, Person: "p1", To: "target"}); err == nil {
		t.Fatal("another person sent the member's waiting task")
	}
	places, err := p.ListPlaces(2, "p2", nil)
	if err != nil || places.CanMove || places.WaitReason == nil || *places.WaitReason != personSeatSerial || places.WaitCause != nil {
		t.Fatalf("places %+v: %v", places, err)
	}
	if _, err := q.Exec(`INSERT INTO meta(name, value, updated) VALUES('taskhold:2', '{"why": "behind T1", "cause": {"kind":"behind_task","task":1}}', 0)`); err != nil {
		t.Fatal(err)
	}
	if places, err = p.ListPlaces(2, "p2", nil); err != nil || places.WaitCause == nil || *places.WaitCause != (hold.Cause{Kind: hold.BehindTask, Task: 1}) {
		t.Fatalf("places %+v: %v", places, err)
	}
	p.Asked = func(int64, string) (bool, error) { return true, nil }
	if places, err = p.ListPlaces(2, "p2", nil); err != nil || places.WaitCause != nil {
		t.Fatalf("a task that asks its reader: %+v %v", places, err)
	}
	task, err := db.GetTask(q, 2)
	if err != nil || task.Device.Valid || task.DeviceBy.Valid {
		t.Fatalf("task changed %+v: %v", task, err)
	}
}

func TestPolicyAcceptsAnUnblockedWaitingTaskAndRejectsDraftsAndBlockers(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'current', 'a1', 'p1', 1, 'p1'), (2, 'waiting', 'a1', 'p1', 2, 'p1'), (3, 'blocker', 'a1', 'p1', 3, 'p1')"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	p := Policy{DB: q, Offline: func(string) (string, bool) { return "", false }, Known: func(string) (bool, error) { return true, nil },
		ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil }, Takes: func(string) hold.Reason { return hold.Reason{} }}
	in := Request{Task: 2, Person: "p1", To: "target"}
	plan, err := p.Prepare(in)
	if err != nil || !plan.Waiting || plan.Move.WaitingCurrent {
		t.Fatalf("waiting plan %+v: %v", plan, err)
	}
	p.PickFor = func(string, string) (string, error) { return "", nil }
	p.PickWaiting = func(string, string) (string, error) { return "busy-shared", nil }
	in.To = "shared"
	if plan, err := p.Prepare(in); err != nil || plan.Move.To != "busy-shared" {
		t.Fatalf("shared choice %+v: %v", plan, err)
	}
	places, err := p.ListPlaces(2, "p1", nil)
	if err != nil || places.Shared == nil || *places.Shared != "busy-shared" {
		t.Fatalf("shared places %+v: %v", places, err)
	}
	in.To = "target"
	p.RunWhy = func(_, _, _ string) (string, error) { return "Not logged in", nil }
	if _, err := p.Prepare(in); err == nil {
		t.Fatal("a machine without a login was accepted")
	}
	p.RunWhy = nil
	if err := db.AddBlock(q, 2, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Prepare(in); err == nil {
		t.Fatal("blocked task accepted")
	}
	if _, err := db.RemoveBlock(q, 2, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("UPDATE tasks SET queued_by = NULL WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Prepare(in); err == nil {
		t.Fatal("draft accepted")
	}
}

func TestOnlyItsPersonCanSendWaitingWorkButAnOfflineCurrentHelperCanBeTakenOver(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, device) VALUES(1, 'current', 'a1', 'p1', 1, 'p1', 'old'), (2, 'waiting', 'a1', 'p1', 2, 'p1', 'old')"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	p := Policy{DB: q, Self: "self", Offline: func(string) (string, bool) { return "old", true }, Known: func(string) (bool, error) { return true, nil },
		PickFor: func(string, string) (string, error) { return "", nil }, ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil },
		Takes: func(node string) hold.Reason {
			if node == "old" {
				return hold.Reason{Kind: hold.DeviceOffline}
			}
			return hold.Reason{}
		}}
	in := Request{Task: 2, Person: "p2", From: "old", To: "new"}
	if _, err := p.Prepare(in); err == nil || !strings.Contains(err.Error(), "Only the person this agent works for") {
		t.Fatalf("other person sent waiting task: %v", err)
	}
	places, err := p.ListPlaces(2, "p2", nil)
	if err != nil || places.CanMove {
		t.Fatalf("waiting places %+v: %v", places, err)
	}
	in.Person = "p1"
	if plan, err := p.Prepare(in); err != nil || !plan.Waiting || !plan.SourceOffline {
		t.Fatalf("owner's waiting move %+v: %v", plan, err)
	}
	// A released task may be sent to a helper on the machine it already names.
	p.Takes = func(string) hold.Reason { return hold.Reason{} }
	p.Offline = func(string) (string, bool) { return "", false }
	in.To = "old"
	if plan, err := p.Prepare(in); err != nil || !plan.Waiting || plan.Move.To != "old" {
		t.Fatalf("same-device send %+v: %v", plan, err)
	}
	in.To = "new"
	p.Offline = func(string) (string, bool) { return "old", true }
	p.Takes = func(node string) hold.Reason {
		if node == "old" {
			return hold.Reason{Kind: hold.DeviceOffline}
		}
		return hold.Reason{}
	}
	task, err := db.GetTask(q, 2)
	if err != nil || task.Device.String != "old" || task.DeviceBy.Valid || task.Claim != 0 {
		t.Fatalf("source changed %+v: %v", task, err)
	}
	helper, err := team.NewSeat(q, "a1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, device) VALUES(3, 'helper', ?, 'p1', 3, 'p1', 'old')", helper); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, helper, 3, taskCurrent); err != nil {
		t.Fatal(err)
	}
	plan, err := p.Prepare(Request{Task: 3, Person: "p2", From: "old", To: "new"})
	if err != nil || plan.Waiting || !plan.SourceOffline {
		t.Fatalf("offline helper takeover %+v: %v", plan, err)
	}
}

func TestUnstartedStandingCurrentTaskCanBeSent(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'waiting', 'a1', 'p1', 1, 'p1')")
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	p := teamMachines(q, "p1")
	p.WaitingReason = func(string) string { return "No device starts it" }
	places, err := p.ListPlaces(1, "p1", nil)
	if err != nil || !places.CanMove || places.WaitReason == nil || *places.WaitReason != "No device starts it" {
		t.Fatalf("places: %+v %v", places, err)
	}
	plan, err := p.Prepare(Request{Task: 1, Person: "p1", To: "target"})
	if err != nil || !plan.Waiting || !plan.Move.WaitingCurrent {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	storetest.Exec(t, q, "INSERT INTO task_refs(task, claim, ref, started_at) VALUES(1, 0, 'ref', 1)")
	if _, err := p.Prepare(Request{Task: 1, Person: "p1", To: "target"}); err == nil {
		t.Fatal("started task accepted")
	}
}
