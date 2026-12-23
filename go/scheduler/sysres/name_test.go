package sysres

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

// A home's own machine is named by its node's device, and by the computer's name before its node has a row.
func TestAHomesOwnMachineIsNamedByItsDevice(t *testing.T) {
	q, home := storetest.Open(t), t.TempDir()
	if got := OwnName(q, home); got != MachineName() {
		t.Fatalf("no node yet: %q", got)
	}
	id, err := db.NodeID(home, q)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_a', 'p1', 'Studio', 'h', 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO nodes(id, joined_at, last_seen, device) VALUES(?, 1, 1, 'dev_a')", id); err != nil {
		t.Fatal(err)
	}
	if got := OwnName(q, home); got != "Studio" {
		t.Fatalf("with a device: %q", got)
	}
}
