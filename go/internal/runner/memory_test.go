package runner

import "testing"

// A temp's memory is its agent's folder: it goes up as memory/<file>, its note as its own, and a launch on that folder sees the agent's
// session working in it.
func TestATempsMemoryIsItsAgentsFolder(t *testing.T) {
	agent := session{Agent: "agents/a1"}
	temp := session{Agent: "agents/a2", Memory: "agents/a1/memory"}
	for _, c := range []struct {
		s          session
		path, want string
	}{
		{agent, "agents/a1/memory/x.md", "memory/x.md"},
		{agent, "agents/a1/handoff.md", "handoff.md"},
		{temp, "agents/a1/memory/x.md", "memory/x.md"},
		{temp, "agents/a2/handoff.md", "handoff.md"},
	} {
		if got, err := c.s.upPath(c.path); err != nil || got != c.want {
			t.Errorf("%+v: %s goes up as %q %v, want %q", c.s, c.path, got, err, c.want)
		}
	}
	r := &Runner{sessions: map[string]session{"a1": agent, "a2": temp, "a3": {Handle: "h"}}}
	if !r.memoryInUse("a2", "agents/a1/memory") || r.memoryInUse("a1", "agents/a3/memory") || r.memoryInUse("a3", "agents/a3/memory") {
		t.Fatal("memoryInUse")
	}
	delete(r.sessions, "a1")
	if r.memoryInUse("a2", "agents/a1/memory") {
		t.Fatal("a temp alone shares its memory folder with no one")
	}
}
