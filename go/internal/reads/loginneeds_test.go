package reads

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

func TestLegacyLoginMarkersDoNotAddAnAlert(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	worker := teamtest.Key(t, e.Home, "worker")
	run(t, e, "INSERT INTO accounts(name, owner, created_at, folder) VALUES('shared', 'p1', 0, 'shared')")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, account, terminal, stall_kind) VALUES(?, 'STALLED', 1, 'shared', 'pane', 'login')", worker)
	if err := db.SetNoRoom(e.DB, "shared", db.NoRoom{Since: 1, Kind: "login", Room: "no other account"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetLoginNeed(e.DB, "shared", db.LoginNeed{Since: 1}); err != nil {
		t.Fatal(err)
	}
	view := requestsViewOf(t, e, nil)
	if len(view["turn"].([]map[string]any)) != 0 || len(view["alerts"].([]map[string]any)) != 0 {
		t.Fatalf("legacy login data raised a request: %v", view)
	}
}
