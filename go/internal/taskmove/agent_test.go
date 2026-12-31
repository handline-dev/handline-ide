package taskmove

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// agentRig is p1's agent a1 on old, with new and theirs (another person's, not shared) beside it.
func agentRig(t *testing.T) (*sql.DB, Policy) {
	t.Helper()
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	seedAgent(t, q)
	storetest.Exec(t, q, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	p := Policy{DB: q, Self: "old", Offline: func(string) (string, bool) { return "", false }, Known: func(string) (bool, error) { return true, nil },
		Takes: func(string) hold.Reason { return hold.Reason{} }}
	p.Current = func(string) string { return "old" }
	p.Automatic = func(string, int64, string) (string, error) { return "new", nil }
	p.ShareOf = func(node string) (nodes.Share, error) {
		if node == "theirs" {
			return nodes.Share{Person: "p2"}, nil
		}
		return nodes.Share{Person: "p1"}, nil
	}
	p.PickFor = func(string, string) (string, error) { return "", nil }
	return q, p
}

func pickOf(t *testing.T, q *sql.DB) string {
	t.Helper()
	pick, err := team.AgentDevicePick(q, "a1")
	if err != nil {
		t.Fatal(err)
	}
	return pick
}

func TestOnlyItsPersonPicksAndOnlyADeviceOpenToThem(t *testing.T) {
	_, p := agentRig(t)
	for _, in := range []Request{
		{Agent: "a1", Person: "p2", From: "old", To: "new"},
		{Agent: "a1", Person: "p1", From: "old", To: "theirs"},
		{Agent: "a1", Person: "p1", From: "elsewhere", To: "new"},
	} {
		if _, err := p.PrepareAgent(in); err == nil {
			t.Fatalf("%+v was not refused", in)
		}
	}
	plan, err := p.PrepareAgent(Request{Agent: "a1", Person: "p1", From: "old", To: "new"})
	if err != nil || plan.Settled || !plan.LongWait || plan.Move.Task != 0 || plan.Move.To != "new" {
		t.Fatalf("a pick waits for the turn: %+v %v", plan, err)
	}
}

// A pick with no move records itself, a move keeps it in the transaction, and Automatic takes it away.
func TestAPickIsRecordedAndAutomaticTakesItAway(t *testing.T) {
	q, p := agentRig(t)
	m := &Mover{DB: q, Ports: &policyPorts{p: p}}
	row, err := m.Start(Request{Agent: "a1", Person: "p1", From: "old", To: "old", RequestID: "one"})
	if err != nil || row.State != "done" || pickOf(t, q) != "old" {
		t.Fatalf("the current device: %+v %v %q", row, err, pickOf(t, q))
	}
	again, err := m.Start(Request{Agent: "a1", Person: "p1", From: "old", To: "old", RequestID: "one"})
	if err != nil || again.ID != row.ID {
		t.Fatalf("a resend: %+v %v", again, err)
	}
	if _, err := m.Start(Request{Agent: "a1", Person: "p1", From: "old", To: Automatic, RequestID: "two"}); err != nil || pickOf(t, q) != "" {
		t.Fatalf("Automatic: %v %q", err, pickOf(t, q))
	}
}

// A task in hand takes the choice with the pick, and set to Automatic on its own menu no longer goes by the pick.
func TestATaskSetToAutomaticShowsAutomatic(t *testing.T) {
	q, p := agentRig(t)
	storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')")
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if err := team.SetAgentDevicePick(q, "a1", "old"); err != nil {
		t.Fatal(err)
	}
	places, err := p.ListPlaces(1, "p1", nil)
	if err != nil || !places.Chosen {
		t.Fatalf("picked: %+v %v", places.choice, err)
	}
	m := &Mover{DB: q, Ports: &policyPorts{p: p}}
	if _, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: Automatic, RequestID: "one"}); err != nil {
		t.Fatal(err)
	}
	places, err = p.ListPlaces(1, "p1", nil)
	if err != nil || places.Chosen || pickOf(t, q) != "old" {
		t.Fatalf("set to Automatic: %+v, pick %q, %v", places.choice, pickOf(t, q), err)
	}
}

// A pick of the device the conversation is on only records it, and one is not made while the agent runs a task for someone else.
func TestAPickOfWhereTheConversationIsMovesNothing(t *testing.T) {
	q, p := agentRig(t)
	p.Current = func(string) string { return "new" }
	storetest.Exec(t, q, "INSERT INTO agent_state(agent, state, updated, node) VALUES('a1', 'IDLE', 1, 'old')")
	plan, err := p.PrepareAgent(Request{Agent: "a1", Person: "p1", From: "new", To: "old"})
	if err != nil || !plan.Settled {
		t.Fatalf("%+v %v", plan, err)
	}
	storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, run_as) VALUES(1, 'work', 'a1', 'p2', 1, 'p2')")
	storetest.Exec(t, q, "UPDATE agent_state SET current_task = 1")
	for _, person := range []string{"p1", "p2"} {
		if _, err := p.PrepareAgent(Request{Agent: "a1", Person: person, From: "new", To: "new"}); err == nil {
			t.Fatalf("%s picked while the agent runs for another person", person)
		}
	}
}

// A move that finds the task changed by the turn it waited out is planned again, against the agent as it is then.
func TestAMoveIsPlannedAgainWhenTheTurnChangedTheTask(t *testing.T) {
	q, _ := agentRig(t)
	ports := &changingPorts{}
	m := &Mover{DB: q, Ports: ports}
	row, err := m.Start(Request{Agent: "a1", Person: "p1", From: "old", To: "new", RequestID: "one"})
	if err != nil {
		t.Fatal(err)
	}
	m.Wait()
	row, err = actions.Get(q, row.ID)
	if err != nil || row.State != actions.Done || !ports.again {
		t.Fatalf("%+v %v, planned again %v", row, err, ports.again)
	}
}

// changingPorts finds the task changed at its first drain, and nothing left to move at the second plan.
type changingPorts struct {
	testPorts
	again bool
}

func (p *changingPorts) Prepare(in Request) (Plan, error) {
	p.again = in.Again
	return Plan{Agent: in.Agent, LongWait: true, Settled: in.Again, Move: taskwrites.DeviceMove{Person: in.Person, From: in.From, To: in.To}}, nil
}

func (*changingPorts) Drain(Plan, func() error) (func(), error) { return func() {}, ErrChanged }

// policyPorts prepares by the policy, for choices that move nothing.
type policyPorts struct {
	testPorts
	p Policy
}

func (p *policyPorts) Prepare(in Request) (Plan, error) {
	if in.Agent != "" {
		return p.p.PrepareAgent(in)
	}
	return p.p.Prepare(in)
}

// A task kept on one device and worked by a session on another reads the session's device, and picking the kept one moves the session.
func TestATaskKeptOnOneDeviceWorkedOnAnotherReadsTheSessionsDevice(t *testing.T) {
	q, p := agentRig(t)
	p.Current = func(string) string { return "new" }
	storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')")
	if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, q, "UPDATE agent_state SET node = 'new', terminal = 'pane' WHERE agent = 'a1'")
	places, err := p.ListAgentPlaces("a1", "p1", nil)
	if err != nil || places.Current == nil || *places.Current != "new" {
		t.Fatalf("agent places %+v: %v", places, err)
	}
	if _, err := p.Prepare(Request{Task: 1, Person: "p1", From: "old", To: "new"}); err == nil {
		t.Fatal("the task's move started from the device its session is not on")
	}
	plan, err := p.PrepareAgent(Request{Agent: "a1", Person: "p1", From: "new", To: "old"})
	if err != nil || plan.Settled || plan.Move.From != "new" || plan.Move.To != "old" || !plan.Move.FromSession {
		t.Fatalf("picking the kept device: %+v %v", plan, err)
	}
}
