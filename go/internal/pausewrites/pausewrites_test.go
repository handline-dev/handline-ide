package pausewrites

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// A resume with no machine On switches the caller's machine On, the master's own for a caller that is no machine, and none once one is On.
func TestSwitchOnIfNoneSwitchesTheCallersMachineOrTheMasters(t *testing.T) {
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	storetest.Exec(t, d, "INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev-main', 'p1', 'main', 'hm', 1)")
	storetest.Exec(t, d, "INSERT INTO nodes(id, joined_at, working, device) VALUES('m0', 1, 0, 'dev-main'), ('n1', 1, 0, NULL)")
	storetest.Exec(t, d, "INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'member', 0)")
	storetest.Exec(t, d, "INSERT INTO devices(id, person, name, token_hash, created) SELECT 'dev-box', id, 'box', 'h', 1 FROM people")
	storetest.Exec(t, d, "UPDATE nodes SET device = 'dev-box' WHERE id = 'n1'")
	switchOn := func(device string) (string, string) {
		t.Helper()
		tx, err := d.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Commit() }()
		id, name, err := switchOnIfNone(tx, device, "m0")
		if err != nil {
			t.Fatal(err)
		}
		return id, name
	}
	if id, name := switchOn("dev-box"); id != "n1" || name != "box" {
		t.Fatalf("the caller's machine: %q %q", id, name)
	}
	if id, _ := switchOn("dev-box"); id != "" {
		t.Fatalf("one is On already: %q", id)
	}
	storetest.Exec(t, d, "UPDATE nodes SET working = 0")
	if id, name := switchOn("phone"); id != "m0" || name != "main" {
		t.Fatalf("a caller that is no machine: %q %q", id, name)
	}
}
