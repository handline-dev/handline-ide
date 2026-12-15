package store

import "testing"

// A helper's copy of its agent's tool, model and effort goes; the agent's own stay.
func TestAHelpersCopiedToolGoesAndItsAgentsStays(t *testing.T) {
	got := afterStep(t, 202, "seat_tool_follows",
		"SELECT group_concat(COALESCE(vendor || ' ' || model || ' ' || effort, 'none'), ', ') FROM (SELECT * FROM agents ORDER BY id)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at, vendor, model, effort, hired_from) VALUES"+
			"(1, 1, 'a', 'p1', 0, 'codex', 'm', 'high', NULL), (2, 1, 'a-2', 'p1', 0, 'codex', 'm', 'high', 'a1')")
	if got != "codex m high, none" {
		t.Fatalf("agent and helper keep %q", got)
	}
}
