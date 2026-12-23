package chatwrites

import (
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
)

// A person talks with another person's agent in a seat of their own: their message and the task it opens go to that seat, kept for them,
// and never to the agent's own row; their own agent's chat is the agent's.
func TestAPersonsMessageToAnotherPersonsAgentGoesToTheirSeatOfIt(t *testing.T) {
	r := newRig(t)
	bob := teamtest.Key(t, r.home, "bob")
	for _, q := range []storetest.Stmt{
		storetest.Q("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"),
		storetest.Q("UPDATE agents SET owner = 'p2' WHERE 'a' || id = ?", bob)} {
		if _, err := r.db.Exec(string(q.Text), q.Args...); err != nil {
			t.Fatal(err)
		}
	}
	s := r.server("")
	r.result(r.one(s, "chat.send", `{"agent":"bob","body":"hello","request_id":"o1"}`))
	_, seat, err := team.FindSeat(r.db, bob, "p1")
	if err != nil || seat == "" || seat == bob {
		t.Fatalf("the founder's seat of Kim's agent: %q %v", seat, err)
	}
	var owner, target string
	if err := r.db.QueryRow("SELECT a.owner, (SELECT target FROM requests WHERE body = 'hello') FROM agents a WHERE 'a' || a.id = ?", seat).Scan(&owner, &target); err != nil {
		t.Fatal(err)
	}
	if owner != "p1" || target != seat {
		t.Fatalf("the seat is kept for %q and the message went to %q, want p1 and %s", owner, target, seat)
	}
	r.result(r.one(s, "chat.send", `{"agent":"bob","body":"fix the build","task":{"title":"Fix the build"},"request_id":"o2"}`))
	if err := r.db.QueryRow("SELECT owner FROM tasks WHERE title = 'Fix the build'").Scan(&owner); err != nil || owner != seat {
		t.Fatalf("the founder's task for Kim's agent went to %q (%v), want their seat %s", owner, err, seat)
	}
	r.result(r.one(s, "chat.send", `{"agent":"alice","body":"hi alice","request_id":"o3"}`))
	if err := r.db.QueryRow("SELECT target FROM requests WHERE body = 'hi alice'").Scan(&target); err != nil || target != teamtest.Key(t, r.home, "alice") {
		t.Fatalf("a message to the founder's own agent went to %q (%v)", target, err)
	}
}
