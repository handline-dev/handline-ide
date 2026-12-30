package taskmove

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

const taskCurrent = true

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
	if _, err := p.Prepare(in); err == nil {
		t.Fatal("another person moved an online task")
	}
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
