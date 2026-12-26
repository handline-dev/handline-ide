package runner

import (
	"slices"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

type binaryStub struct {
	agent.Agent
	name, binary string
}

func (b binaryStub) Name() string   { return b.name }
func (b binaryStub) Binary() string { return b.binary }

func TestInstalledCLIsFollowsTheDriverBinary(t *testing.T) {
	for name, binary := range map[string]string{"stubfound": "/bin/sh", "stubmissing": "", "stubgone": "/no/such/program"} {
		real, ok := agent.New("claude", agent.Host{})
		if !ok {
			t.Fatal("no claude driver")
		}
		stub := binaryStub{Agent: real, name: name, binary: binary}
		agent.Register(stub)
		agent.RegisterAgent(name, func(agent.Host) agent.Agent { return stub })
	}
	got := InstalledCLIs()
	if !slices.Contains(got, "stubfound") || slices.Contains(got, "stubmissing") || slices.Contains(got, "stubgone") {
		t.Fatalf("InstalledCLIs = %v", got)
	}
}
