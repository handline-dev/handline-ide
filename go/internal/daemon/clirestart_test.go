package daemon

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/devices"
)

// A CLI update owes a restart to the sessions of that vendor open on that machine, and to no other.
func TestACLIUpdateOwesARestartToTheOpenSessionsOfItsVendor(t *testing.T) {
	board, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { board.Close() })
	vendors := map[string]string{"open": "codex", "other": "claude", "closed": "codex"}
	d := &Daemon{db: board, cfg: Config{Log: func(string, ...any) {}},
		nodes: &nodes.Registry{DB: board, Self: "m0", VendorOf: func(agent string) string { return vendors[agent] }}}
	for agent := range vendors {
		if err := sessionstate.Terminal(board, agent, "term-"+agent, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := board.Exec("UPDATE agent_state SET closed_at = 1 WHERE agent = 'closed'"); err != nil {
		t.Fatal(err)
	}
	d.oweCLIRestarts("m0", "codex")
	owed, err := db.CLIRestartsOwed(board)
	if err != nil || len(owed) != 1 || owed["open"] != "term-open" {
		t.Fatalf("%v %v", owed, err)
	}
}

func TestCLIInstallReplaySurvivesRestartWithRunnerOffline(t *testing.T) {
	board, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { board.Close() })
	if _, err := board.Exec("INSERT INTO devices(id, person, name, token_hash, created) VALUES('device', 'p1', 'box', 'hash', 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := board.Exec("INSERT INTO nodes(id, joined_at, device) VALUES('runner', 1, 'device')"); err != nil {
		t.Fatal(err)
	}
	row, _, err := actions.Begin(board, actions.KindCLIUpdate, "runner:claude", "request", "installing", map[string]any{"person": "p1", "install": true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	d := &Daemon{db: board, cfg: Config{Log: func(string, ...any) {}}, nodes: &nodes.Registry{DB: board, Self: "main"}}
	got, err := d.startCLIInstall(devices.Device{ID: "device"}, "claude", "p1", "request")
	if err != nil || got["id"] != row.ID {
		t.Fatalf("replay: %v %v", got, err)
	}
	if _, err := d.startCLIInstall(devices.Device{ID: "device"}, "claude", "p1", "new"); err == nil {
		t.Fatal("an offline device accepted a new install")
	}
}
