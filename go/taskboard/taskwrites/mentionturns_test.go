package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// A person's comment that names another person by handle puts that person's turn on the task, the comment its ask, and their comment
// takes it off; an agent's comment naming them, or a person naming themself, puts on none.
func TestAPersonsHandleInAPersonsCommentGivesThemATurn(t *testing.T) {
	t.Parallel()
	sdb, home, _ := discardEnvHome(t)
	names := teamtest.DB(t, home)
	people := "INSERT INTO people(id, display_name, handle, role, created_at) VALUES(2, 'Mia', 'mia', 'member', 0), (3, 'Lee', 'lee', 'member', 0) " +
		"ON CONFLICT(id) DO UPDATE SET handle = excluded.handle"
	exec(t, sdb, people, "UPDATE people SET handle = 'boss' WHERE id = 1")
	exec(t, names, people, "UPDATE people SET handle = 'boss' WHERE id = 1")
	for id := 1; id <= 5; id++ {
		exec(t, sdb, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(%d, 'part', 'worker', 'p1', 1, 1)", id))
	}
	f := &fakeTeller{db: sdb}
	n := 0
	comment := func(by string, task int, text string) map[string]any {
		t.Helper()
		n++
		agent := by
		if strings.HasPrefix(by, "p") {
			agent = ""
		}
		s := rpc.NewServer(auth{as(t, home, agent)}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB, s.Names = sdb, names
		Register(s, home, f, nil, nil)
		if by == "p2" { // a member's paired device
			s.Wrap("task.comment.add", func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
				return func(c *rpc.Conn, p map[string]any) (any, error) {
					c.Caller = rpc.Caller{Kind: "person", Key: "p2", Role: "member", Info: map[string]any{"kind": "person", "key": "p2", "name": "Mia"}}
					return next(c, p)
				}
			})
		}
		return call(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"task.comment.add","params":{"task":%d,"text":%q,"request_id":"m%d"}}`, task, text, n))[0]
	}
	top := func(task int) string {
		t.Helper()
		turns, err := db.Turns(sdb, int64(task))
		if err != nil {
			t.Fatal(err)
		}
		if len(turns) == 0 {
			return ""
		}
		return turns[len(turns)-1].Agent + " by " + turns[len(turns)-1].By
	}

	if said := okSaid(t, comment("p1", 1, "@mia can you check the copy?")); !strings.Contains(said, "it waits on") {
		t.Errorf("said %q", said)
	}
	if got := top(1); got != "p2 by p1" {
		t.Fatalf("T1's top turn: %q", got)
	}
	okSaid(t, comment("p2", 1, "@boss reads fine")) // naming who asked answers them, and asks them nothing
	if got := top(1); got != "" {
		t.Fatalf("Mia's answer left %q on top", got)
	}

	okSaid(t, comment("worker", 2, "@mia this is for you to know"))
	if got := top(2); got != "" {
		t.Fatalf("an agent's comment put %q on", got)
	}

	okSaid(t, comment("p1", 3, "@boss a note to myself"))
	if got := top(3); got != "" {
		t.Fatalf("one's own handle put %q on", got)
	}

	// asked themself, the founder asks Mia: their own turn stays under hers, and comes back with her answer
	exec(t, sdb, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(4, 1, 'p1', 'which?', '"+as(t, home, "worker")+"', 1)")
	okSaid(t, comment("p1", 4, "@mia which do you like?"))
	if got := top(4); got != "p2 by p1" {
		t.Fatalf("T4's top turn: %q", got)
	}
	okSaid(t, comment("p2", 4, "the first"))
	if got := top(4); !strings.HasPrefix(got, "p1 by ") {
		t.Fatalf("after Mia's answer T4's top is %q", got)
	}
	// two named, each a turn of their own, the second never a rewrite of the first's question
	okSaid(t, comment("p1", 4, "@mia @lee one more look?"))
	if turns, _ := db.Turns(sdb, 4); len(turns) != 3 || turns[1].Agent != "p2" || turns[2].Agent != "p3" || turns[1].Comment == 0 {
		t.Fatalf("T4 carries %+v", turns)
	}

	// no room for the turns: no one is asked, and the comment answers the writer's own turn
	exec(t, sdb, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(5, 1, '"+as(t, home, "other")+"', 'review', '"+
		as(t, home, "worker")+"', 1), (5, 2, 'p1', 'which?', '"+as(t, home, "other")+"', 1)")
	if said := okSaid(t, comment("p1", 5, "@mia @lee the first, ask them")); !strings.Contains(said, "no one named gets a turn") {
		t.Errorf("said %q", said)
	}
	if got := top(5); got != as(t, home, "other")+" by "+as(t, home, "worker") {
		t.Fatalf("T5's top turn: %q", got)
	}
}
