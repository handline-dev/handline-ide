package compose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/kit/storetest"
)

// A move that waits names what holds an agent: a permission prompt or a question waiting for a person, else a turn.
func TestAMoveNamesWhatHoldsASessionAtAPrompt(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p := &Parts{db: d, home: home}
	p.SetPrompts(&prompts.Env{})
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated) VALUES('worker', 'RUNNING', 1)"); err != nil {
		t.Fatal(err)
	}
	if got := p.moveBlocker("worker"); got != "in a turn" {
		t.Fatalf("%q", got)
	}
	for tool, want := range map[string]string{"Bash": "waiting for your OK on a permission prompt", "AskUserQuestion": "waiting for your answer to its question"} {
		b, _ := json.Marshal(map[string]any{"tool": tool, "command": "x", "since": 1700})
		if err := os.MkdirAll(filepath.Join(home, "waiting"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "waiting", "worker.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		if got := p.moveBlocker("worker"); got != want {
			t.Fatalf("%s: %q, want %q", tool, got, want)
		}
	}
}
