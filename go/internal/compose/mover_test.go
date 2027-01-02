package compose

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

// A move that does not land leaves the pin as it was: an agent's own, which the move to another tool rewrote, and a helper's agent's,
// which a helper on another tool does not read. A helper that followed its agent's tool, model and effort follows them still, and a move of a person's seat puts the agent's back.
func TestUndoingAMoveKeepsThePin(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "") // the undo writes the roster, which an agent's session may not
	home := filepath.Join(t.TempDir(), "home")
	database, err := storetest.OpenAt(t, paths.DBFile(home))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	accounts := team.Accounts{Home: home}
	t.Cleanup(func() { storetest.ForgetShared(paths.DBFile(home)) })
	if _, err := accounts.Add("main", ""); err != nil {
		t.Fatal(err)
	}
	codex, err := accounts.Add("cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	list := `{"fetched_at":"2026-12-14T00:00:00Z","models":[{"slug":"gpt-6-luna","visibility":"list","priority":1}]}`
	if err := os.WriteFile(filepath.Join(codex, "models_cache.json"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, database, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w', 1)")
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at, account) VALUES(1, 1, 'lead', 'p1', 1, 'main')")
	storetest.Exec(t, database, `INSERT INTO agents(id, workspace, name, owner, created_at, hired_from, vendor, model)
		VALUES(2, 1, 'temp', 'p1', 1, 'a1', 'codex', 'gpt-6-luna')`)
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(3, 1, 'follower', 'p1', 1, 'a1')")
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(4, 1, 'seat', 'p2', 1, 'a1')")
	mover := (&Parts{}).newMover(&lifecycle.Manager{Home: home}, nil, nil)

	for _, c := range []struct{ agent, model string }{{"a1", "gpt-6-luna"}, {"a2", "opus"}, {"a2", "gpt-6-luna"}, {"a3", "gpt-6-luna"}, {"a4", "gpt-6-luna"}} {
		end, _, err := sessionstate.AskEnd(database, sessionstate.End{Agent: c.agent, ID: "move", Step: "starting", StepAt: 1, Why: "forced", AskedBy: "p1", Next: "fresh", NextModel: c.model}, sessionstate.EndNow)
		if err != nil || end == nil {
			t.Fatalf("%v: %+v %v", c, end, err)
		}
		end, err = sessionstate.ApplyEndModel(database, *end, func(tx db.Q) ([]sessionstate.EndModelChange, error) {
			changes, why, err := mover.E.ApplyEndModel(tx, c.agent, c.model, "human")
			if why != "" {
				t.Fatalf("%v refused: %s", c, why)
			}
			return changes, err
		})
		if err != nil || end == nil {
			t.Fatalf("%v: %+v %v", c, end, err)
		}
		stop, outcome, err := sessionstate.AskEnd(database, sessionstate.End{Agent: c.agent, ID: "stop", Step: "starting", StepAt: 2, Why: "stop", AskedBy: "p1", Next: "nothing"}, sessionstate.EndNow)
		if err != nil || outcome != sessionstate.EndChanged {
			t.Fatalf("%v stopped: %s %v", c, outcome, err)
		}
		if _, err := sessionstate.DeleteEnd(database, *stop); err != nil {
			t.Fatal(err)
		}
		var pin string
		if err := database.QueryRow("SELECT COALESCE(account, '') FROM agents WHERE id = 1").Scan(&pin); err != nil || pin != "main" {
			t.Fatalf("%v undone: the agent's pin is %q (%v)", c, pin, err)
		}
	}
	var own int
	if err := database.QueryRow("SELECT COUNT(*) FROM agents WHERE id IN (1, 3, 4) AND COALESCE(vendor, model, effort) IS NOT NULL").Scan(&own); err != nil || own != 0 {
		t.Fatalf("%d of the agent, its following helper and a person's seat hold a tool, model or effort after the undos (%v)", own, err)
	}
}
