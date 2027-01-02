package reads

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// agents.list status says the machine each open session's terminal is on, and the one recorded for it when that is another.
func TestTheStatusRowSaysWhereASessionIsAndWhereItIsRecordedWhenTheyDiffer(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	if err := os.WriteFile(joined.NodeIDFile(e.Home), []byte("mini\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO nodes(id, person, joined_at, master_number) VALUES('mini', 1, 0, 1), ('air', 1, 0, 1)")
	cases := []struct {
		name, terminal, row string
		closed              int
		on, recorded        any
	}{
		{"here", "%1", "", 0, "mini", nil},
		{"there", "air:%2", "air", 0, "air", nil},
		{"stale", "%3", "air", 0, "mini", "air"},
		{"unrecorded", "air:%4", "", 0, "air", "mini"},
		{"closed", "%5", "", 9, nil, nil},
		{"gone", "", "air", 0, nil, "air"},
		{"never", "", "", 0, nil, nil},
	}
	for _, c := range cases {
		addAgent(t, e, c.name, "")
		key := teamtest.Key(t, e.Home, c.name)
		if c.terminal != "" || c.row != "" {
			run(t, e, "INSERT INTO agent_state(agent, state, updated, terminal, closed_at) VALUES(?, 'IDLE', 0, ?, NULLIF(?, 0))", key, c.terminal, c.closed)
		}
		if c.row != "" {
			run(t, e, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, ?, '%9', 0)", key, c.row)
		}
	}
	got, err := logServer(e).Dispatch(rpc.Caller{Kind: "agent", Key: teamtest.Key(t, e.Home, "here"), Role: "agent"}, "t", "", "agents.list",
		map[string]any{"status": true})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]map[string]any{}
	for _, a := range got.(map[string]any)["agents"].([]map[string]any) {
		rows[a["key"].(string)] = a
	}
	for _, c := range cases {
		row := rows[teamtest.Key(t, e.Home, c.name)]
		if row["session_on"] != c.on || row["recorded_on"] != c.recorded {
			b, _ := json.Marshal([]any{row["session_on"], row["recorded_on"]})
			t.Errorf("%s: %s", c.name, b)
		}
	}
}
