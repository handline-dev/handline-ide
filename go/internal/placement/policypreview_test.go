package placement

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
)

func TestOwnTasksPreviewUsesProspectiveListWithoutWriting(t *testing.T) {
	p, _, _ := rig(t)
	p.Copies = copied{}
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil }
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal, node) VALUES('a1', 'IDLE', 1, 'pane', 'r1')")
	check := func(node, value, want string) {
		t.Helper()
		moves, err := p.PreviewOwnTasks("p1", node, value)
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if len(moves) != 0 {
				t.Fatalf("unexpected moves: %+v", moves)
			}
			return
		}
		if len(moves) != 1 || moves[0].Agent != "a1" || moves[0].To == nil || *moves[0].To != want {
			t.Fatalf("moves: %+v, want %s", moves, want)
		}
	}
	check("r1", config.OwnTasksTogether, "m0")
	check("r1", config.OwnTasksStandby, "m0")
	check("m0", config.OwnTasksSolo, "m0")
	storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'solo' WHERE id = 'r1'")
	check("m0", config.OwnTasksSolo, "m0")
	check("m0", config.OwnTasksTogether, "m0") // the pick ends r1's Solo
	storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'standby' WHERE id = 'm0'")
	moves, err := p.PreviewOwnTasks("p1", "r1", config.OwnTasksStandby)
	if err != nil || len(moves) != 1 || moves[0].To != nil {
		t.Fatalf("no device can start: %+v %v", moves, err)
	}
	storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = NULL")
	var value string
	if err := p.DB.QueryRow("SELECT COALESCE(own_tasks, '') FROM nodes WHERE id = 'r1'").Scan(&value); err != nil || value != "" {
		t.Fatalf("preview wrote setting: %q %v", value, err)
	}
	storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = 'r1' WHERE id = 1")
	check("r1", config.OwnTasksStandby, "")
}

func TestOwnTasksPreviewKeepsSessionsOnUnavailableEligibleDevices(t *testing.T) {
	for _, test := range []struct {
		name, value  string
		busy, shared bool
		want         string
	}{
		{"free solo", config.OwnTasksSolo, false, false, ""},
		{"busy solo", config.OwnTasksSolo, true, false, ""},
		{"busy solo with shared", config.OwnTasksSolo, true, true, ""},
		{"busy together", config.OwnTasksTogether, true, false, ""},
		{"busy standby", config.OwnTasksStandby, true, false, "wait"},
		{"busy standby with shared", config.OwnTasksStandby, true, true, "r1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			p, here, _ := rig(t)
			p.Copies = copied{}
			p.Reg.ShareOf = func(node string) (nodes.Share, error) {
				if node == "r1" && test.shared {
					return nodes.Share{Mode: config.ShareTeam, Person: "p2"}, nil
				}
				if node == "r1" {
					return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil
				}
				return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
			}
			storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, 'pane')")
			if test.busy {
				working(t, p, "m0")
				here.CPU = 95
			}
			moves, err := p.PreviewOwnTasks("p1", "m0", test.value)
			if err != nil {
				t.Fatal(err)
			}
			if test.want == "" && len(moves) == 0 {
				return
			}
			if len(moves) != 1 || moves[0].Agent != "a1" {
				t.Fatalf("moves: %+v", moves)
			}
			if test.want == "wait" && moves[0].To == nil {
				return
			}
			if moves[0].To == nil || *moves[0].To != test.want {
				t.Fatalf("moves: %+v", moves)
			}
		})
	}
}

func TestOwnTasksPreviewKeepsUnavailableRunnerOnTheList(t *testing.T) {
	for _, reason := range []string{"offline", "login", "updating"} {
		t.Run(reason, func(t *testing.T) {
			p, _, _ := rig(t)
			p.Copies = copied{}
			p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil }
			storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'standby' WHERE id = 'm0'")
			storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal, node) VALUES('a1', 'IDLE', 1, 'pane', 'r1')")
			switch reason {
			case "offline":
				unheard(p)
			case "login":
				p.Reg.StartsOn = func(string, string) (bool, team.AccountOff) { return false, team.AccountOff{} }
				p.Reg.Hear("r1", runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"claude"}}}, time.Now())
			case "updating":
				p.HoldVendor("r1", "claude", "updating")
			}
			moves, err := p.PreviewOwnTasks("p1", "r1", config.OwnTasksTogether)
			if err != nil || len(moves) != 0 {
				t.Fatalf("%s: moves %+v, error %v", reason, moves, err)
			}
		})
	}
}
