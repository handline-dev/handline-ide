package reads

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

// Kim reads bob through her seat of it: agents.list and agent.get give her the seat's state under bob's name, its agents rows reach her as
// bob's and bob's own do not; the owner and the agents list no seat of Kim's, and its rows are kept from the owner.
func TestAPersonReadsTheirSeatUnderTheAgentsName(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	seat, err := team.SeatFor(e.DB, bob, "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, '{"state":"running"}', 1), (?, '{"state":"idle"}', 1)`, bob, seat)
	s := rpc.NewServer(nil, "x", 0, "local", func(string, ...any) {})
	Register(s, *e)
	list := func(c rpc.Caller) map[string]map[string]any {
		t.Helper()
		got, err := s.Dispatch(c, "t", "", "agents.list", nil)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]any{}
		for _, a := range got.(map[string]any)["agents"].([]map[string]any) {
			out[a["key"].(string)] = a
		}
		return out
	}
	kim := rpc.Caller{Kind: "person", Key: "p2", Role: "member"}
	owner := rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}
	for name, c := range map[string]rpc.Caller{"Kim": kim, "the owner": owner, "bob": {Kind: "agent", Key: bob, Role: "agent"}} {
		if _, listed := list(c)[seat]; listed {
			t.Errorf("%s lists Kim's seat", name)
		}
	}
	want := map[string]string{"Kim": "idle", "the owner": "running"}
	bobsName := list(owner)[bob]["name"]
	for name, c := range map[string]rpc.Caller{"Kim": kim, "the owner": owner} {
		row := list(c)[bob]
		if row["state"] != want[name] || row["hired_from"] != nil || row["name"] != bobsName {
			t.Errorf("%s's agents.list row of bob: %v, want state %s", name, row, want[name])
		}
		one, err := s.Dispatch(c, "t", "", "agent.get", map[string]any{"agent": bob})
		if got := one.(map[string]any); err != nil || got["state"] != want[name] || got["key"] != bob {
			t.Errorf("%s's agent.get of bob: %v %v", name, got, err)
		}
	}

	row := func(agent string) *stream.Event {
		return &stream.Event{Topic: "agents", Type: "agent.changed", Agent: &agent, Data: json.RawMessage(`{"key":"` + agent + `","state":"idle"}`)}
	}
	for _, c := range []struct {
		person, agent string
		hidden        bool
	}{{"p1", seat, true}, {"p2", seat, false}, {"p1", bob, false}, {"p2", bob, true}} {
		if got := e.EventHidden(c.person, row(c.agent)); got != c.hidden {
			t.Errorf("%s reading %s's row: hidden %v", c.person, c.agent, got)
		}
	}
	mine := e.EventFor("p2", row(seat))
	var view map[string]any
	if mine == nil || *mine.Agent != bob || json.Unmarshal(mine.Data, &view) != nil || view["key"] != bob || view["name"] != bobsName {
		t.Errorf("Kim's seat's row reached her as %v", mine)
	}
	if e.ShownAs("p2", seat) != bob || e.ShownAs("p1", seat) != seat || e.ShownAs("p2", bob) != bob {
		t.Error("a seat's events are shown as its agent's to its own person alone")
	}
}
