package db

import (
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/devices"
)

func TestDeviceRemovalExpiresAndIsPruned(t *testing.T) {
	store := DeviceStore{DB: storetest.Open(t)}
	if _, err := store.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Alex', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	device := devices.Device{ID: "device", Name: "phone", Person: "p1"}
	if _, err := store.AddReplacing(device, "hash", ""); err != nil {
		t.Fatal(err)
	}
	const at int64 = 10
	if err := store.RecordRemoval(device.ID, "hash", device.Person, "p2", at); err != nil {
		t.Fatal(err)
	}
	if found, err := store.Delete(device.ID); err != nil || !found {
		t.Fatal(found, err)
	}
	retention := int64(devices.RemovalRetention / time.Second)
	if retention != 30*24*60*60 {
		t.Fatalf("retention is %d seconds", retention)
	}
	if name, when, err := store.Removal("hash", at-1); err != nil || name != "Alex" || when != at {
		t.Fatal(name, when, err)
	}
	if _, when, err := store.Removal("hash", at); err != nil || when != 0 {
		t.Fatalf("at expiry: %d %v", when, err)
	}
	if err := store.PruneRemovals(at); err != nil {
		t.Fatal(err)
	}
	if _, when, err := store.Removal("hash", 0); err != nil || when != 0 {
		t.Fatalf("after pruning: %d %v", when, err)
	}
	if _, known, err := store.ByTokenHash("hash"); err != nil || known {
		t.Fatal("the revoked device still authenticates", known, err)
	}
}
