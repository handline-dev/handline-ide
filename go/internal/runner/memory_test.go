package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAgentFilesWithUnknownAndLegacyMemory(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "agents/a2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "agents/a2/handoff-note-12.md"), []byte("note"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home}}
	for _, test := range []struct {
		name, stored string
		want         []string
	}{
		{"unknown", `{"agent":"agents/a2","memory_unknown":true}`, []string{"agents/a2/handoff-note-12.md"}},
		{"legacy", `{"agent":"agents/a2"}`, []string{"agents/a2/memory", "agents/a2/handoff-note-12.md"}},
		{"shared", `{"agent":"agents/a2","memory":"agents/a1/memory"}`, []string{"agents/a1/memory", "agents/a2/handoff-note-12.md"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var saved session
			if err := json.Unmarshal([]byte(test.stored), &saved); err != nil {
				t.Fatal(err)
			}
			want := make([]string, len(test.want))
			for i, path := range test.want {
				want[i] = filepath.Join(home, path)
			}
			if got := r.agentFiles(saved); !reflect.DeepEqual(got, want) {
				t.Fatalf("agent files = %v, want %v", got, want)
			}
		})
	}
}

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
		{agent, "agents/a1/handoff-note-12.md", "handoff-note-12.md"},
		{temp, "agents/a1/memory/x.md", "memory/x.md"},
		{temp, "agents/a2/handoff-note-12.md", "handoff-note-12.md"},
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
