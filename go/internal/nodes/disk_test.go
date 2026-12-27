package nodes

import (
	"testing"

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
