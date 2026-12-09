package taskwrites

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

type openPages map[string]bool

func (p openPages) Open(agent string) bool { return p[agent] }

// An agent's turn to a person with page carries its open page; one with no page open, or page with no person's turn, is refused. The
// hold of that page ending gives the turn back with the daemon's line; a turn on a comment with no page stays.
func TestAPageAskGoesBackWhenTheHoldEnds(t *testing.T) {
	t.Parallel()
	sdb, home, _ := discardEnvHome(t)
	exec(t, sdb, "INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'sign in', 'worker', 'manager', 1, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(2, 'ask', 'other', 'manager', 1, 1)")
	f := &fakeTeller{db: sdb}
	pages := openPages{}
	run := func(agent, rid string, task int, params string) map[string]any {
		s := rpc.NewServer(auth{as(t, home, agent)}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB, s.Names = sdb, teamtest.DB(t, home)
		Register(s, home, f, nil, pages)
		return call(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"task.comment.add","params":{"task":%d,"request_id":%q%s}}`, task, rid, params))[0]
	}
	ask := `,"text":"sign in to GitHub","turn":"human","page":true`
	if got := errText(run("worker", "a", 1, ask)); got != "you have no browser page open to put before them: open it with hl browser, then ask" {
		t.Errorf("no page open: %q", got)
	}
	if run("worker", "b", 1, `,"text":"x","turn":"other","page":true`)["error"] == nil {
		t.Error("page with an agent's turn was taken")
	}
	if n := count(t, sdb, "SELECT COUNT(*) FROM task_comments"); n != 0 {
		t.Fatalf("%d comments left by refusals", n)
	}
	worker := as(t, home, "worker")
	pages[worker] = true
	okSaid(t, run("worker", "c", 1, ask))
	pages[as(t, home, "other")] = true
	okSaid(t, run("other", "d", 2, `,"text":"which one?","turn":"human"`))
	if count(t, sdb, "SELECT COUNT(*) FROM task_comments WHERE page = '"+worker+"'") != 1 {
		t.Fatal("the comment does not carry the page")
	}
	if _, ok, err := pageBack(sdb, home, f, 2, worker, "not its page"); ok || err != nil {
		t.Errorf("a turn put on with no page of this agent went back: %v", err)
	}
	back, err := PageGivenBack(sdb, home, f, worker, "Ann gave back the page at https://github.com/login")
	if err != nil || len(back) != 1 || back[0] != 1 {
		t.Fatalf("given back %v, %v", back, err)
	}
	if turns, _ := db.Turns(sdb, 1); len(turns) != 0 {
		t.Errorf("T1 still carries %+v", turns)
	}
	if count(t, sdb, "SELECT COUNT(*) FROM task_comments WHERE task_id = 1 AND author = 'daemon' AND body = 'Ann gave back the page at https://github.com/login'") != 1 {
		t.Error("the daemon's line was not written")
	}
	if turns, _ := db.Turns(sdb, 2); len(turns) != 1 {
		t.Errorf("T2, asked with no page, lost its turn: %+v", turns)
	}
	if back, err := PageGivenBack(sdb, home, f, worker, "again"); err != nil || len(back) != 0 {
		t.Errorf("a second end gave back %v, %v", back, err)
	}
}
