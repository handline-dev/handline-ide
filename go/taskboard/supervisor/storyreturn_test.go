package supervisor

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

func TestStoryReturnsWhenItsOwnAgentFinishesTheLastChild(t *testing.T) {
	r := newRig(t)
	agent := r.k("alice")
	r.agentUp(agent)
	story := r.newTask(agent, agent, "request")
	if _, err := r.DB.Exec("UPDATE tasks SET request=id, own_part='done' WHERE id=?", story); err != nil {
		t.Fatal(err)
	}
	child, err := db.NewTask(r.DB, "child", agent, agent, story, db.DefaultPriority, "", 0, "")
	r.must(err)
	_, err = db.SetTaskQueued(r.DB, child, agent)
	r.must(err)
	tx, err := r.DB.Begin()
	r.must(err)
	result, err := taskwrites.MarkDone(tx, r.home, agent, taskwrites.DoneIn{Task: child, Words: "finished"})
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	r.must(tx.Commit())
	result.Tell(r.Env, child, agent)
	if current, held, err := db.CurrentTask(r.DB, agent); err != nil || !held || current != story {
		t.Fatalf("current task %d, held %v: %v", current, held, err)
	}
	var body string
	if err := r.DB.QueryRow("SELECT body FROM requests WHERE target=? AND kind='task' ORDER BY id DESC LIMIT 1", agent).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "Your own part is done") || !strings.Contains(body, "result of the whole") {
		t.Fatalf("return delivery: %q", body)
	}
}

func TestFailingExplicitChildTellsTheAgentTurnOnce(t *testing.T) {
	r := newRig(t)
	alice, bob := r.k("alice"), r.k("bob")
	r.agentUp(alice)
	r.agentUp(bob)
	story, err := db.NewTask(r.DB, "request", alice, "p1", 0, db.DefaultPriority, "", 0, "")
	r.must(err)
	_, err = db.SetTaskQueued(r.DB, story, "p1")
	r.must(err)
	r.must(db.PushTurn(r.DB, story, db.Turn{Agent: bob, By: alice, Ask: "help", Since: 1}))
	child, err := db.NewTask(r.DB, "work", alice, bob, story, db.DefaultPriority, "", 0, "")
	r.must(err)
	_, err = db.SetTaskQueued(r.DB, child, bob)
	r.must(err)
	r.must(db.AddBlock(r.DB, story, child))
	tx, err := r.DB.Begin()
	r.must(err)
	result, err := taskwrites.MarkDone(tx, r.home, alice, taskwrites.DoneIn{Task: child, Words: "FAILED: could not build"})
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	r.must(tx.Commit())
	result.Tell(r.Env, child, alice)
	var count int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE target=? AND body LIKE '%FAILED: could not build%'", bob).Scan(&count))
	if count != 1 {
		t.Fatalf("the agent turn received %d failure notices", count)
	}
}
