package placement

import (
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/storetest"
)

func TestIdleSessionReturnsToItsWorkspaceDeviceOnlyWithRoom(t *testing.T) {
	for _, test := range []struct {
		name                                                                                          string
		homeBusy, runnerBusy, forced, first, standby, allStandby, kept, picked, noTask, onHome, moves bool
	}{
		{name: "home has room", moves: true},
		{name: "home is solo", first: true, moves: true},
		{name: "runner is standby", standby: true, moves: true},
		{name: "all devices on standby", standby: true, allStandby: true, moves: true},
		{name: "picked runner is standby", standby: true, picked: true},
		{name: "home is full", homeBusy: true},
		{name: "both full and forced", homeBusy: true, runnerBusy: true, forced: true},
		{name: "task keeps runner", kept: true},
		{name: "agent picks runner", picked: true},
		{name: "no task", noTask: true},
		{name: "session at full home", homeBusy: true, onHome: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			p, here, hear := rig(t)
			p.Copies = copied{}
			p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil }
			storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)")
			storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task, terminal, node) VALUES('a1', 'IDLE', 1, 1, 'pane', 'r1')")
			if test.first {
				storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'solo' WHERE id = 'm0'")
			}
			if test.standby {
				storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'standby' WHERE id = 'r1'")
			}
			if test.allStandby {
				storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'standby' WHERE id = 'm0'")
			}
			if test.homeBusy {
				working(t, p, "m0")
				here.CPU = 95
			}
			if test.runnerBusy {
				hear("r1", heard{cpu: 95})
				storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, node) VALUES('a8', 'RUNNING', 1, 'r1')")
			}
			if test.forced {
				p.Passes = func(string) bool { return true }
			}
			if test.kept {
				storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1' WHERE id = 1")
			}
			if test.picked {
				storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = 'r1' WHERE id = 1")
			}
			if test.noTask {
				storetest.Exec(t, p.DB, "UPDATE agent_state SET current_task = NULL WHERE agent = 'a1'")
				storetest.Exec(t, p.DB, "DELETE FROM tasks WHERE id = 1")
			}
			if test.onHome {
				storetest.Exec(t, p.DB, "UPDATE agent_state SET node = NULL WHERE agent = 'a1'")
			}
			if got := p.Relocates("bob"); got != test.moves {
				t.Fatalf("relocates=%v, want %v", got, test.moves)
			}
		})
	}
}
