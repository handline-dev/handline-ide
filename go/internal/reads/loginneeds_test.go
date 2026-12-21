package reads

import (
	"reflect"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestMoveLoginNeedsCountsOnlyTheCallersAgentsAndPrefersTheirCurrentAccounts(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	for _, name := range []string{"lead", "worker", "reviewer", "member"} {
		addAgent(t, e, name, "")
	}
	lead := teamtest.Key(t, e.Home, "lead")
	worker := teamtest.Key(t, e.Home, "worker")
	reviewer := teamtest.Key(t, e.Home, "reviewer")
	member := teamtest.Key(t, e.Home, "member")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 0)")
	run(t, e, "UPDATE agents SET owner = 'p2' WHERE 'a' || id = ?", member)
	run(t, e, "UPDATE agents SET name = 'agent-' || id, workspace = (SELECT workspace FROM agents WHERE 'a' || id = ?) WHERE 'a' || id IN (?, ?, ?)", lead, worker, reviewer, member)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, account) VALUES(?, 'closed', 1, 'second'), (?, 'closed', 1, 'second')", lead, worker)

	var workspace string
	if err := e.DB.QueryRow("SELECT 'w' || workspace FROM agents WHERE 'a' || id = ?", lead).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	e.LoginNeedFor = func(agent, person, target string) (*team.LoginNeed, string, error) {
		if person != "p1" || agent == member || target != "runner" {
			t.Fatalf("preview evaluated an unexpected agent or destination: %s %s %s", agent, person, target)
		}
		if agent == reviewer {
			return &team.LoginNeed{Machine: target, Vendor: "claude", Accounts: []string{"first"}}, "first", nil
		}
		return &team.LoginNeed{Machine: target, Vendor: "claude", Accounts: []string{"first", "second"}}, "", nil
	}
	caller := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}}
	preview, err := e.moveLoginNeeds(caller, map[string]any{"workspace": workspace, "machine": "runner"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"needs": []map[string]any{
		{"login_need": team.LoginNeed{Machine: "runner", Vendor: "claude", Accounts: []string{"second", "first"}}, "agent_count": 2},
		{"login_need": team.LoginNeed{Machine: "runner", Vendor: "claude", Accounts: []string{"first"}}, "agent_count": 1},
	}}
	if !reflect.DeepEqual(preview, want) {
		t.Fatalf("preview = %#v, want %#v", preview, want)
	}
}

func TestAStalledAccountsFallbackStaysUntilEveryStalledDeviceIsCovered(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "first", "")
	addAgent(t, e, "second", "")
	first := teamtest.Key(t, e.Home, "first")
	second := teamtest.Key(t, e.Home, "second")
	run(t, e, "INSERT INTO accounts(name, owner, created_at, folder) VALUES('shared', 'p1', 0, 'shared')")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, account, terminal, stall_kind) VALUES(?, 'STALLED', 1, 'shared', 'one', 'login'), (?, 'STALLED', 1, 'shared', 'two', 'login')", first, second)
	if err := db.SetNoRoom(e.DB, "shared", db.NoRoom{Since: 1, Kind: "login", Room: "no other account"}); err != nil {
		t.Fatal(err)
	}
	secondCovered := false
	e.LoginNeedFor = func(agent, _, _ string) (*team.LoginNeed, string, error) {
		switch agent {
		case first:
			return &team.LoginNeed{Machine: "first-device", Vendor: "claude", Accounts: []string{"shared"}}, "", nil
		case second:
			if secondCovered {
				return &team.LoginNeed{Machine: "second-device", Vendor: "claude", Accounts: []string{"shared"}}, "", nil
			}
		}
		return nil, "", nil
	}
	view := requestsViewOf(t, e, nil)
	if len(view["turn"].([]map[string]any)) != 1 || len(view["alerts"].([]map[string]any)) != 1 {
		t.Fatalf("an uncovered device lost its fallback: %v", view)
	}
	secondCovered = true
	view = requestsViewOf(t, e, nil)
	if len(view["turn"].([]map[string]any)) != 2 || len(view["alerts"].([]map[string]any)) != 0 {
		t.Fatalf("covered devices kept their fallback: %v", view)
	}
}
