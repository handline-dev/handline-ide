package nodes

import (
	"testing"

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
