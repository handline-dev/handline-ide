package reads

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
)

// A low disk is one needs-you item on daemon.status, in plain words, until the housekeeping watch takes it away.
func TestAFullDiskIsOneMachineNeedOnTheStatus(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	if n := e.machineNeeds(); len(n) != 0 {
		t.Fatalf("an item with room: %v", n)
	}
	db.SetCursor(e.DB, "disk_full_since", 1_700_000_000)
	db.SetCursor(e.DB, "disk_full_free", 3<<30)
	n := e.machineNeeds()
	item, _ := n[0].(map[string]any)
	if len(n) != 1 || item["kind"] != "disk" || !strings.Contains(item["text"].(string), "disk low, 3.0 GB free") || item["since"] == nil {
		t.Fatalf("%v", n)
	}
	db.ClearCursor(e.DB, "disk_full_since")
	if n := e.machineNeeds(); len(n) != 0 {
		t.Fatalf("the item stayed: %v", n)
	}
}

// The low disk is named by the machine's device, a rename included, and its node id goes where the app opens that device from.
func TestALowDiskNamesItsDeviceAndCarriesItsNodeID(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	node, err := joined.NodeID(e.Home, nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_own', 'p1', 'Mini', 'h', 1)")
	run(t, e, "INSERT INTO nodes(id, joined_at, last_seen, device) VALUES(?, 1, 1, 'dev_own')", node)
	run(t, e, "INSERT INTO cursors(name, row_id, updated) VALUES('disk_full_since', 1700000000, 1), ('disk_full_free', ?, 1)", int64(3<<30))
	for _, name := range []string{"Mini", "Studio"} {
		run(t, e, "UPDATE devices SET name = ? WHERE id = 'dev_own'", name)
		h, err := e.Health()
		if err != nil || h.Text != name+": disk low" || h.Kind != kindNeed || h.Machine != node {
			t.Fatalf("health: %+v %v", h, err)
		}
		items, _, err := e.ForYou()
		if err != nil || len(items) != 1 || items[0]["title"] != name+": disk low, 3.0 GB free" || items[0]["machine"] != node {
			t.Fatalf("for you: %v %v", items, err)
		}
		warnings, err := e.founderWarnings()
		if err != nil || len(warnings) != 1 || warnings[0].view["machine"] != node {
			t.Fatalf("warning: %v %v", warnings, err)
		}
	}
}
