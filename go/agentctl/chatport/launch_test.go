package chatport

import (
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

const notAdopted = false

func TestNewLaunchHidesTheOldHolderUntilAnotherBinds(t *testing.T) {
	p := &Port{}
	s := p.state("agent")
	s.generation, s.state, s.tasksKnown = 1, "idle", true
	s.tasks = []agent.Task{{}}
	p.NewLaunch("agent")
	s.state, s.tasksKnown = "idle", true // a late record from the old holder
	if _, known := p.Idle("agent"); known {
		t.Fatal("old holder's idle was visible")
	}
	if _, known := p.Background("agent"); known {
		t.Fatal("old holder's background was visible")
	}
	s.generation++ // settling the old holder also advances generation
	if _, known := p.Idle("agent"); known {
		t.Fatal("settling exposed an old holder record")
	}
	if err := p.bind("agent", "node", "new-holder", notAdopted); err != nil {
		t.Fatal(err)
	}
	s.state, s.tasksKnown = "idle", true // the new holder reports its own state
	if idle, known := p.Idle("agent"); !known || !idle {
		t.Fatal("new holder's idle was hidden")
	}
	if _, known := p.Background("agent"); !known {
		t.Fatal("new holder's background was hidden")
	}
}
