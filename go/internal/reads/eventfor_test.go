package reads

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team/teamtest"
)

// An agent.changed row reaches Kim with what the agent last said to her and how much of it she has not seen, not the owner's; the owner
// reads it as logged.
func TestAnAgentEventCarriesEachPersonsOwnLastWordAndUnseen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, ?, 'p2', 'for Kim', 'queued', 'ask')", bob)
	logged := &stream.Event{Topic: "agents", Type: "agent.changed", Agent: &bob,
		Data: json.RawMessage(`{"key":"x","last_to_founder":{"text":"the owner's"},"founder_unread":3,"founder_seen":9}`)}
	if e.EventFor("p1", logged) != nil {
		t.Error("the owner's event was rendered again")
	}
	mine := e.EventFor("p2", logged)
	var view map[string]any
	if mine == nil || json.Unmarshal(mine.Data, &view) != nil {
		t.Fatalf("Kim's event: %v", mine)
	}
	last, _ := view["last_to_founder"].(map[string]any)
	if last["text"] != "for Kim" || view["founder_unread"] != float64(1) || view["founder_seen"] != float64(0) || view["key"] != "x" {
		t.Errorf("Kim's row: %v", view)
	}
}
