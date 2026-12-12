package supervisor

import (
	"testing"

	"github.com/handline/handline/go/data/db"
)

// What only a person can act on goes to the person whose agent raised it: a member's agent's decision is the member's, not the first
// owner's.
func TestAnAgentsDecisionGoesToItsOwner(t *testing.T) {
	r := newRig(t)
	for _, s := range []string{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)",
		"UPDATE agents SET owner = 'p2' WHERE 'a' || id = '" + r.k("bob") + "'"} {
		if _, err := r.DB.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	rid, err := r.RaiseDecision(r.DB, r.k("bob"), "A or B?", "test", "", "", 0, 0)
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
	other, err := r.RaiseDecision(r.DB, r.k("alice"), "C or D?", "test", "", "", 0, 0)
	if req, _ := db.GetRequest(r.DB, other); err != nil || req.Target != "p1" {
		t.Fatalf("an owner's agent's card goes to the owner: %+v %v", req, err)
	}
}
