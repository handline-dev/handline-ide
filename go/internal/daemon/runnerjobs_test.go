package daemon

import (
	"testing"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// A heartbeat forgets, on the runner, the jobs of an agent the master no longer has; a live agent's jobs there stay.
func TestARunnerForgetsTheJobsOfAnAgentTheMasterNoLongerHas(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	master, _, home, _, r := masterWithRunnerAs(t, nil, func(*runner.Config) {})
	bob, err := paths.AgentKeyIn(master.db, "bob")
	if err != nil || bob == "" {
		t.Fatalf("bob's key %q %v", bob, err)
	}
	store := protected.New(home)
	for _, agent := range []string{bob, "a9999"} {
		if err := store.Put(sessiontoken.JobsNS, agent, "4300 2.0"); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.SendBeat(); err != nil {
		t.Fatal(err)
	}
	if _, kept := store.Get(sessiontoken.JobsNS, "a9999"); kept {
		t.Fatal("the gone agent's job is still kept on the runner")
	}
	if _, kept := store.Get(sessiontoken.JobsNS, bob); !kept {
		t.Fatal("the live agent's job was forgotten")
	}
}
