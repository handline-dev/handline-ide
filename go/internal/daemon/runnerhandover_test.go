package daemon

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

type handoverTerm struct{ term.Backend }

func (handoverTerm) ListTerminals() map[string]bool { return map[string]bool{"%1": true} }

func (handoverTerm) PanePid(handle string) int {
	if handle == "%1" {
		return 123
	}
	return 0
}

func TestFailedSessionWriteRemovesTheOldRunnerState(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(runner.StateFile(home), []byte(`{"stale":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{cfg: Config{Home: home, Log: func(string, ...any) {}}}
	d.replaceRunnerSessionsWith(func() error { return errors.New("write failed") })
	if _, err := os.Stat(runner.StateFile(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old state still present: %v", err)
	}
}

func TestFormerMainKeepsSessionWhenMemoryLookupFails(t *testing.T) {
	home := t.TempDir()
	database, err := storetest.OpenAt(t, filepath.Join(home, "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if _, err := database.Exec("INSERT INTO agent_state(agent, state, updated, terminal, worktree) VALUES('a1', 'IDLE', 1, '%1', '/work')"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("DROP TABLE agents"); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{db: database, cfg: Config{Home: home, Terminal: handoverTerm{}, Log: func(string, ...any) {}}}
	if err := d.keepRunnerSessions(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(runner.StateFile(home))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	saved := got["a1"]
	if saved["handle"] != "%1" || saved["pid"] != float64(123) || saved["folder"] != "/work" || saved["agent"] == "" || saved["memory_unknown"] != true || saved["memory"] != nil {
		t.Fatalf("session: %s", data)
	}
}

func TestFormerMainKeepsItsOpenSessionsEvenWhenThePIDIsUnknown(t *testing.T) {
	home := t.TempDir()
	database, err := storetest.OpenAt(t, filepath.Join(home, "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	for _, statement := range []sqltext.SQL{
		"INSERT INTO agent_state(agent, state, updated, terminal, worktree) VALUES('a1', 'IDLE', 1, '%1', '/work')",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a2', 'IDLE', 1, '%2')",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a3', 'IDLE', 1, 'remote:%3')",
	} {
		if _, err := database.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(runner.StateFile(home), []byte(`{"stale":{"handle":"%9"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{db: database, cfg: Config{Home: home, Terminal: handoverTerm{}}}
	if err := d.keepRunnerSessions(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(runner.StateFile(home))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["a1"]["handle"] != "%1" || got["a1"]["pid"] != float64(123) || got["a1"]["folder"] != "/work" || got["a2"]["handle"] != "%2" || got["a2"]["pid"] != float64(0) {
		t.Fatalf("sessions: %s", data)
	}
}
