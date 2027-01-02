package db

import (
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/devices"
)

func TestAnyPickEndsTheSoloOnAPersonsOtherDevice(t *testing.T) {
	database := storetest.Open(t)
	for _, query := range []sqltext.SQL{
		"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)",
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('one', 'p2', 'one', 'h1', 1), ('two', 'p2', 'two', 'h2', 1)",
		"INSERT INTO nodes(id, person, joined_at, device) VALUES('n1', 2, 1, 'one'), ('n2', 2, 1, 'two')",
	} {
		storetest.Exec(t, database, query)
	}
	for _, choice := range []string{"standby", "together", ""} { // "" is a reset
		storetest.Exec(t, database, "UPDATE nodes SET own_tasks = 'solo' WHERE id = 'n1'")
		found, err := (DeviceStore{DB: database}).SetNode("two", "p2", devices.NodeSet{OwnTasks: &choice})
		if err != nil || !found {
			t.Fatalf("set %q: %v %v", choice, found, err)
		}
		var first string
		if err := database.QueryRow("SELECT COALESCE(own_tasks, '') FROM nodes WHERE id = 'n1'").Scan(&first); err != nil {
			t.Fatal(err)
		}
		if first != "" {
			t.Fatalf("%q left the other on %q", choice, first)
		}
	}
}

func TestSoloMovesAtomicallyBetweenAPersonsDevices(t *testing.T) {
	database := storetest.Open(t)
	for _, query := range []sqltext.SQL{
		"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)",
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('one', 'p2', 'one', 'h1', 1), ('two', 'p2', 'two', 'h2', 1)",
		"INSERT INTO nodes(id, person, joined_at, device, own_tasks) VALUES('n1', NULL, 1, 'one', 'solo'), ('n2', NULL, 1, 'two', NULL)",
	} {
		storetest.Exec(t, database, query)
	}
	choice := "solo"
	found, err := (DeviceStore{DB: database}).SetNode("two", "p2", devices.NodeSet{OwnTasks: &choice})
	if err != nil || !found {
		t.Fatalf("set solo: %v %v", found, err)
	}
	var first, second string
	if err := database.QueryRow("SELECT COALESCE(own_tasks, '') FROM nodes WHERE id = 'n1'").Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT COALESCE(own_tasks, '') FROM nodes WHERE id = 'n2'").Scan(&second); err != nil {
		t.Fatal(err)
	}
	if first != "" || second != "solo" {
		t.Fatalf("solo moved: %q %q", first, second)
	}
	var owner int
	if err := database.QueryRow("SELECT person FROM nodes WHERE id = 'n2'").Scan(&owner); err != nil || owner != 2 {
		t.Fatalf("solo device owner: %d %v", owner, err)
	}
}
