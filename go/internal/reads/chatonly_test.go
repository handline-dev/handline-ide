package reads

import (
	"testing"

	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team/teamtest"
)

type noTerminalRuntime struct{ cli.Agent }

func (noTerminalRuntime) ChatOnly() bool { return true }

// An agent view says chat_only for a runtime that has no terminal launch line, and not for one that has.
func TestAgentViewMarksARuntimeWithNoTerminal(t *testing.T) {
	cli.RegisterAgent("no-terminal-probe", func(cli.Host) cli.Agent { return noTerminalRuntime{} })
	e := testEnv(t)
	addAgent(t, e, "plain", "")
	addAgent(t, e, "chatty", "")
	teamtest.Set(t, e.Home, "chatty", "vendor", "no-terminal-probe")
	for name, want := range map[string]bool{"plain": false, "chatty": true} {
		got, err := e.agentGet(nil, map[string]any{"agent": teamtest.Key(t, e.Home, name)})
		if err != nil {
			t.Fatal(err)
		}
		if view := got.(map[string]any); view["chat_only"] != want {
			t.Errorf("%s: chat_only %v, want %v", name, view["chat_only"], want)
		}
	}
}
