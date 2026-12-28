package nodes

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

// A project's worktree setup is kept for the machine its disk names: a runner's by its node id, never as this machine's.
func TestARunnersDiskNamesItsNode(t *testing.T) {
	if got := (&Runner{node: "air"}).Disk().Node(); got != "air" {
		t.Fatalf("a runner's disk names %q", got)
	}
	if got := (worktreepool.Local{}).Node(); got != "" {
		t.Fatalf("this machine's disk names %q", got)
	}
}

// A runner from before runner.git.lines is told to update; a refusal says its own reason.
func TestLinesErrorsReadPlainly(t *testing.T) {
	old := linesError("MacBook Air", rpc.BadRequestError("no such method: runner.git.lines", "method", rpc.NoSuchMethod))
	if old.Error() != "MacBook Air runs an older Handline; update it to see these lines" {
		t.Fatalf("%v", old)
	}
	if got := linesError("MacBook Air", rpc.Refused("line 2 is too long to show", "git", "")); got.Error() != "line 2 is too long to show" {
		t.Fatalf("%v", got)
	}
}

// An agent's project is on the machine its open task is placed on, else on its workspace's.
func TestAnAgentsProjectIsOnItsOpenTasksMachineBeforeItsWorkspaces(t *testing.T) {
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	for _, q := range []sqltext.SQL{
		"INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/w/shop', 1, 'm0')",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'r1')",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)",
	} {
		storetest.Exec(t, d, q)
	}
	r := New(d, t.TempDir())
	got := func() string {
		t.Helper()
		node, err := r.machineOf("bob")
		if err != nil {
			t.Fatal(err)
		}
		return node
	}
	if got() != "r1" {
		t.Fatalf("an open task placed on r1: %q", got())
	}
	storetest.Exec(t, d, "UPDATE tasks SET device = NULL")
	if got() != "m0" {
		t.Fatalf("no machine of its own: its workspace's, %q", got())
	}
	storetest.Exec(t, d, "UPDATE tasks SET device = 'r1', discarded_by = 'x', discarded_at = 2")
	if got() != "m0" {
		t.Fatalf("a task thrown away places nothing: %q", got())
	}
}
