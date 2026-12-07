package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// newManager is the devices manager over db, renaming with RenameDevice as the daemon wires it.
func newManager(db *sql.DB) *devices.Manager {
	rename := func(id, name string) (bool, bool, error) { return RenameDevice(db, id, name) }
	return devices.New(devices.SQLStore{DB: db, RenameDevice: rename})
}

// The owner renames a device by its id or its name; the name is trimmed, one line of 1 to 40 characters, no other device's, and a
// rejoin of the machine keeps it.
func TestADeviceIsRenamedAndARejoinKeepsTheName(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := newManager(db)
	join := func(name, node string) devices.Device {
		t.Helper()
		code, _, _ := m.Pair(devices.DefaultTTL)
		_, d, _, _, err := m.RedeemReplacing(devices.Redeeming{Code: code, Name: name, Kind: "mac", Node: node, Machine: "hw-" + node})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	air, mini := join("Air", "n1"), join("Mini", "n2")
	var told []string
	emit := func(typ string, data map[string]any, _ map[string]any, title string) {
		told = append(told, typ+" "+data["name"].(string)+": "+title)
	}
	renamed := 0
	m.Renamed = func() { renamed++ }
	if err := m.Rename(air.ID, "  Studio  ", nil, emit); err != nil {
		t.Fatal(err)
	}
	if len(told) != 1 || told[0] != "device.changed Studio: Air renamed to Studio" || renamed != 1 {
		t.Fatalf("told %v", told)
	}
	if err := m.Rename("Studio", "Desk", nil, nil); err != nil {
		t.Fatal("by its name:", err)
	}
	for _, bad := range []string{"", "   ", "a\nb", strings.Repeat("x", 41)} {
		var e *rpc.Error
		if err := m.Rename(air.ID, bad, nil, nil); !errors.As(err, &e) || e.RPCCode != rpc.InvalidParams {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := m.Rename(air.ID, strings.Repeat("é", 40), nil, nil); err != nil {
		t.Fatal("40 characters:", err)
	}
	if err := m.Rename(air.ID, "mini", nil, nil); err == nil || !strings.HasSuffix(err.Error(), ": Another device is called mini") {
		t.Fatalf("a taken name: %v", err)
	}
	if err := m.Rename(mini.ID, "Mini", nil, nil); err != nil {
		t.Fatal("its own name again:", err)
	}
	if err := m.Rename("dev_none", "x", nil, nil); err == nil || !strings.Contains(err.Error(), "no such device") {
		t.Fatalf("no such device: %v", err)
	}
	if err := m.Rename(air.ID, "Studio", nil, nil); err != nil {
		t.Fatal(err)
	}
	if again := join("Air", "n1"); again.ID != air.ID || again.Name != "Studio" {
		t.Fatalf("rejoined as %+v", again)
	}
}

// The master's own device made anew, its token lost, keeps the name it was given.
func TestTheMastersOwnDeviceKeepsItsNameOnANewToken(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO nodes(id, person, joined_at) VALUES('self', (SELECT MIN(id) FROM people WHERE role = 'owner'), 1)"); err != nil {
		t.Fatal(err)
	}
	_, first, err := devices.EnsureOwn(db, "self", "Computer", "mac", "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := newManager(db).Rename(first, "Studio", nil, nil); err != nil {
		t.Fatal(err)
	}
	_, again, err := devices.EnsureOwn(db, "self", "Computer", "mac", "", time.Now())
	var name string
	if err != nil || again == first || db.QueryRow("SELECT name FROM devices WHERE id = ?", again).Scan(&name) != nil || name != "Studio" {
		t.Fatalf("%s %s %q %v", first, again, name, err)
	}
}
