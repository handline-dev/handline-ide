package reads

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
)

// The reads of one daemon build the view fields once per change: kept while no table under them moves, built again when one does,
// when viewKeep has passed, and for another person.
func TestViewFieldsAreSharedUntilATableUnderThemChanges(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	e.Views = &ViewCache{}
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(`+"?"+`, `+"?"+`, 0)`, bob, `{"name":"`+bob+`","state":"idle"}`)
	first, err := e.viewFields()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := e.viewFields(); again != first {
		t.Fatal("nothing changed: the fields are built again")
	}
	run(t, e, "INSERT INTO operations(id, kind, state, created_at, updated_at) VALUES('op1', 'x', 'running', 1, 1)")
	if again, _ := e.viewFields(); again != first {
		t.Fatal("a table the fields do not read changed: they are built again")
	}
	if v := viewOfAgent(t, e, bob); v["founder_unread"] != float64(0) {
		t.Fatalf("%v", v)
	}
	run(t, e, "INSERT INTO board_requests(ts, requester, target, body, state, kind, edge_ok) VALUES(1, ?, 'p1', 'hi', 'queued', 'ask', 1)", bob)
	if v := viewOfAgent(t, e, bob); v["founder_unread"] != float64(1) {
		t.Fatalf("a new request to the founder shows at once: %v", v)
	}
	now, _ := e.viewFields()
	if other, _ := e.For("p2").viewFields(); other == now {
		t.Fatal("another person's fields are their own")
	}
	key := viewKey(e.DB, e.person())
	if e.Views.get(key, time.Now().Add(viewKeep)) != nil {
		t.Fatal("kept past viewKeep")
	}
}
