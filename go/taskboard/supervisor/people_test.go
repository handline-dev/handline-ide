package supervisor

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestPersonCanOpenTaskForAnotherPersonsAgent(t *testing.T) {
	r := newRig(t)
	_, err := r.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)")
	r.must(err)
	_, err = r.DB.Exec("UPDATE agents SET owner = 'p2' WHERE 'a' || id = ?", r.k("bob"))
	r.must(err)
	out := r.callAs("human", fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.new","params":{"owner":%q,"title":"A job","request_id":"new"}}`, r.k("bob")))
	result, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("task refused: %v", out)
	}
	tid := int64(result["task"].(float64))
	task, err := db.GetTask(r.DB, tid)
	r.must(err)
	origin, seat, err := team.FindSeat(r.DB, r.k("bob"), "p1")
	r.must(err)
	if origin != r.k("bob") || seat == origin || task == nil || task.Owner != seat {
		t.Fatalf("task should belong to the new person seat: task %+v origin %s seat %s", task, origin, seat)
	}
	if !task.SentAt.Valid {
		t.Fatalf("the seat was not asked: %+v", task)
	}
}

// What only a person can act on goes to the person whose agent raised it: a member's agent's decision is the member's, not the first
// owner's.
func TestAnAgentsDecisionGoesToItsOwner(t *testing.T) {
	r := newRig(t)
	for _, s := range []struct {
		q    sqltext.SQL
		args []any
	}{{q: "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)"},
		{q: "UPDATE agents SET owner = 'p2' WHERE 'a' || id = ?", args: []any{r.k("bob")}}} {
		if _, err := r.DB.Exec(string(s.q), s.args...); err != nil {
			t.Fatal(err)
		}
	}
	rid, err := r.RaiseDecision(r.DB, r.k("bob"), "A or B?", "test", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	req, err := db.GetRequest(r.DB, rid)
	if err != nil || req.Target != "p2" {
		t.Fatalf("the card goes to %+v %v", req, err)
	}
	tasks, err := db.TasksForRequest(r.DB, rid)
	if err != nil || len(tasks) != 1 || tasks[0].Owner != "p2" {
		t.Fatalf("the decision task is the member's: %+v %v", tasks, err)
	}
	other, err := r.RaiseDecision(r.DB, r.k("alice"), "C or D?", "test", "", 0, 0)
	if req, _ := db.GetRequest(r.DB, other); err != nil || req.Target != "p1" {
		t.Fatalf("an owner's agent's card goes to the owner: %+v %v", req, err)
	}
}

// Two people's words to one agent land in two seats: the owner's on the agent's own row, a member's on her seat of it, kept for her and so
// run on her accounts alone; an agent's word stays as named.
func TestTwoPeoplesWordsToOneAgentLandInTwoSeats(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	if _, err := r.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DB.Exec("INSERT INTO accounts(name, owner, created_at) VALUES('mine', 'p1', 0), ('mias', 'p2', 0)"); err != nil {
		t.Fatal(err)
	}
	say := func(from, to string) string {
		t.Helper()
		out, err := r.Ask(r.DB, AskIn{Target: to, Body: "hello", Requester: from, Kind: sayKind})
		r.must(err)
		if !out.OK {
			t.Fatalf("%s to %s: %s", from, to, out.Message)
		}
		out.Finish()
		row, err := db.GetRequest(r.DB, out.RID)
		r.must(err)
		return row.Target
	}
	bob, alice := r.k("bob"), r.k("alice")
	if got := say("p1", bob); got != bob {
		t.Fatalf("the owner's word went to %s", got)
	}
	mias := say("p2", bob)
	if mias == bob {
		t.Fatal("Mia's word went to the agent's own row")
	}
	if again := say("p2", bob); again != mias {
		t.Fatalf("Mia's next word went to %s, not her seat %s", again, mias)
	}
	others, err := team.OthersAccounts(r.DB, mias)
	r.must(err)
	if !others["mine"] || others["mias"] {
		t.Fatalf("Mia's seat may not run on %v", others)
	}
	if got := say(alice, bob); got != bob {
		t.Fatalf("an agent's word went to %s", got)
	}
}
