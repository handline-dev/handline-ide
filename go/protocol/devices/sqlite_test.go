package devices

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// A push token is kept on the device's row and listed as push; a new one replaces it; revoking the device drops it with the row.
func TestAPushTokenIsKeptOnTheRowAndGoesWithIt(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := New(SQLStore{DB: db})
	code, _, _ := m.Pair(DefaultTTL)
	token, d, err := m.Redeem(code, "phone", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	push := func() any {
		t.Helper()
		rows, err := m.List("", "")
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		return rows[0]["push"]
	}
	if push() != false {
		t.Fatal("a device that gave no token has push")
	}
	if found, err := m.SetPush(d.ID, Push{Platform: "fcm", Token: "old"}); !found || err != nil {
		t.Fatal(found, err)
	}
	if got, _, _ := (SQLStore{DB: db}).ByTokenHash(hashOf(token)); got.Push == nil || *got.Push != (Push{Platform: "fcm", Token: "old"}) {
		t.Fatalf("the token is read back with its platform: %+v", got.Push)
	}
	if found, err := m.SetPush(d.ID, Push{Platform: "apns", Token: "new", Sandbox: true}); !found || err != nil {
		t.Fatal(found, err)
	}
	if push() != true {
		t.Fatal("a device that gave a token has no push")
	}
	got, _, _ := SQLStore{DB: db}.ByTokenHash(hashOf(token))
	if got.Push == nil || *got.Push != (Push{Platform: "apns", Token: "new", Sandbox: true}) {
		t.Fatalf("the newest token replaces the one before: %+v", got.Push)
	}
	if found, err := m.SetPush("dev_gone", Push{Platform: "fcm", Token: "x"}); found || err != nil {
		t.Fatal("a device that is not paired keeps no token", found, err)
	}
	if _, err := m.Revoke(d.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow("SELECT count(*) FROM devices WHERE push_token IS NOT NULL").Scan(&left); err != nil || left != 0 {
		t.Fatal("a revoked device's token is gone", left, err)
	}
}

// The memory store keeps a push token as the database does: on a paired device, replaced by the next, and refused for one not paired.
func TestTheMemStoreKeepsAPushTokenOnAPairedDeviceOnly(t *testing.T) {
	s := NewMemStore()
	m := New(s)
	code, _, _ := m.Pair(DefaultTTL)
	token, d, err := m.Redeem(code, "phone", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	m.SetPush(d.ID, Push{Platform: "apns", Token: "old", Sandbox: true})
	if found, err := m.SetPush(d.ID, Push{Platform: "fcm", Token: "new"}); !found || err != nil {
		t.Fatal(found, err)
	}
	if got, _, _ := s.ByTokenHash(hashOf(token)); got.Push == nil || *got.Push != (Push{Platform: "fcm", Token: "new"}) {
		t.Fatalf("the newest token replaces the one before: %+v", got.Push)
	}
	if found, err := m.SetPush("dev_gone", Push{Platform: "fcm", Token: "x"}); found || err != nil {
		t.Fatal("a device that is not paired keeps no token", found, err)
	}
}

// A device revoked while its connection is open has no row: its push token is not_found, not accepted.
func TestAPushTokenFromADeviceNotPairedIsNotFound(t *testing.T) {
	s := rpc.NewServer(nil, "x", store.LatestVersion(), "local", func(string, ...any) {})
	Register(s, New(NewMemStore()), nil)
	var call func(*rpc.Conn, map[string]any) (any, error)
	s.Wrap("device.push_token", func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
		call = next
		return next
	})
	c := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "device", Info: map[string]any{"kind": "device", "device": "dev_gone"}}}
	_, err := call(c, map[string]any{"platform": "fcm", "token": "x"})
	if e, ok := err.(*rpc.Error); !ok || e.Code != "not_found" {
		t.Fatalf("got %v", err)
	}
}

// A token Apple or Google no longer takes is dropped, but only while it is still the device's: one the device gave since stays.
func TestDroppingAPushTokenSparesANewerOne(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for name, s := range map[string]Store{"sql": SQLStore{DB: db}, "mem": NewMemStore()} {
		t.Run(name, func(t *testing.T) {
			m := New(s)
			code, _, _ := m.Pair(DefaultTTL)
			token, d, err := m.Redeem(code, "phone", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			pushOf := func() *Push {
				got, _, _ := s.ByTokenHash(hashOf(token))
				return got.Push
			}
			m.SetPush(d.ID, Push{Platform: "apns", Token: "new", Sandbox: true})
			if err := s.DropPush(d.ID, "old"); err != nil || pushOf() == nil {
				t.Fatalf("a stale token's drop took the newer one: %v %+v", err, pushOf())
			}
			if err := s.DropPush(d.ID, "new"); err != nil || pushOf() != nil {
				t.Fatalf("the token is still kept: %v %+v", err, pushOf())
			}
		})
	}
}

// A device keeps the kind it paired as and the client its last hello named, a rename keeps a new name, and devices.list marks the
// caller's own device; an event's row marks none.
func TestADeviceKeepsItsKindClientAndNewName(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := New(SQLStore{DB: db})
	code, _, _ := m.Pair(DefaultTTL)
	token, d, err := m.Redeem(code, "phone", "ios", "", "")
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ = m.Pair(DefaultTTL)
	_, other, _ := m.Redeem(code, "laptop", "", "", "")
	row := func(id string) map[string]any {
		t.Helper()
		rows, err := m.List(d.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r["id"] == id {
				return r
			}
		}
		t.Fatalf("%s not listed", id)
		return nil
	}
	if r := row(d.ID); r["kind"] != "ios" || r["client"] != nil || r["current"] != true {
		t.Fatalf("%v", r)
	}
	if r := row(other.ID); r["kind"] != nil || r["current"] != false {
		t.Fatalf("%v", r)
	}
	at := strings.Repeat("x", 200) // the longest kept
	_, _, _, release, _ := m.Login(token, at, nil)
	release()
	if r := row(d.ID); r["client"] != at {
		t.Fatal("a client of 200 bytes was not kept")
	}
	_, _, _, release, _ = m.Login(token, "app/1.4.0", nil)
	release()
	m.Login(token, strings.Repeat("x", 201), nil) // too long to be a name/version: the last good one stays
	m.Login(token, "", nil)                       // a hello that names none keeps the last
	if r := row(d.ID); r["client"] != "app/1.4.0" {
		t.Fatalf("client %v", r["client"])
	}
}

// A device paired on this Mac is the owner's, and its login says so.
func TestALoginNamesTheDevicesPerson(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := New(SQLStore{DB: db})
	code, _, _ := m.Pair(DefaultTTL)
	token, _, err := m.Redeem(code, "phone", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := actor.Owner(db)
	if _, _, person, _, ok := m.Login(token, "", nil); err != nil || !ok || person != owner {
		t.Fatalf("person %q, owner %q: %v", person, owner, err)
	}
}

// A client that pairs again names the device it held: when that is its own person's and no machine's, it goes in the same write, its
// token dies and its connections close. An id of another person's device, a machine's or one never paired is ignored.
func TestARedeemReplacesOnlyItsOwnPersonsEarlierDevice(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	var mia int64
	db.QueryRow("SELECT id FROM people WHERE display_name = 'Mia'").Scan(&mia)
	m := New(SQLStore{DB: db})
	redeem := func(person, kind, node, replaces string) (string, Device, bool) {
		t.Helper()
		code, _, _ := m.PairAt(DefaultTTL, Door{}, person)
		token, d, _, replaced, err := m.RedeemReplacing(Redeeming{Code: code, Name: "chrome", Kind: kind, Node: node, Replaces: replaces})
		if err != nil {
			t.Fatal(err)
		}
		return token, d, replaced
	}
	oldToken, old, _ := redeem("", "web", "", "")
	closed := false
	m.mu.Lock()
	m.conns[old.ID] = map[int]func(){1: func() { closed = true }}
	m.mu.Unlock()
	_, theirs, _ := redeem(actor.Key(actor.Person, mia), "web", "", "")
	_, machine, _ := redeem("", "mac", "n0123456789abcdef", "")
	newToken, _, replaced := redeem("", "web", "", old.ID)
	if !replaced || m.Know(oldToken) || !m.Know(newToken) || !closed {
		t.Fatalf("the old device stays: replaced %v, old token known %v, closed %v", replaced, m.Know(oldToken), closed)
	}
	for _, other := range []string{theirs.ID, machine.ID, "dev_never"} {
		if _, _, replaced := redeem("", "web", "", other); replaced {
			t.Fatalf("%s was replaced", other)
		}
	}
	var left int
	db.QueryRow("SELECT COUNT(*) FROM devices WHERE id IN (?, ?)", theirs.ID, machine.ID).Scan(&left)
	if left != 2 {
		t.Fatalf("another person's device or a machine went: %d left", left)
	}
}

// A machine that joins again from a new home (a new node id, the same machine) keeps its one device, node and name, and its old token
// dies.
func TestAMachineThatJoinsAgainKeepsItsDeviceAndNode(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := New(SQLStore{DB: db})
	join := func(name, node, machine string) (string, Device) {
		t.Helper()
		code, _, _ := m.Pair(DefaultTTL)
		token, d, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: name, Kind: "mac", Node: node, Machine: machine})
		if err != nil {
			t.Fatal(err)
		}
		return token, d
	}
	oldToken, first := join("Air", "n1", "hw1")
	if _, err := db.Exec("UPDATE nodes SET working = 0"); err != nil {
		t.Fatal(err)
	}
	newToken, again := join("Air (2)", "n2", "hw1")
	if again.ID != first.ID || again.Node != "n1" || !again.On || again.Name != "Air" {
		t.Fatalf("joined again: %+v, first %+v", again, first)
	}
	var devs, nodes int
	if err := db.QueryRow("SELECT COUNT(*) FROM devices").Scan(&devs); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM nodes WHERE machine = 'hw1'").Scan(&nodes); err != nil {
		t.Fatal(err)
	}
	if devs != 1 || nodes != 1 {
		t.Fatalf("%d devices, %d nodes of the machine", devs, nodes)
	}
	if _, ok, _ := (SQLStore{DB: db}).ByTokenHash(hashOf(oldToken)); ok {
		t.Fatal("the old token still works")
	}
	if got, ok, _ := (SQLStore{DB: db}).ByTokenHash(hashOf(newToken)); !ok || got.ID != first.ID {
		t.Fatal("the new token is not the device's", got)
	}
	if _, same := join("Air", "n1", ""); same.ID != first.ID {
		t.Fatal("the same node id did not join again", same)
	}
	if _, other := join("Mini", "n3", "hw2"); other.ID == first.ID || other.Node != "n3" {
		t.Fatal("another machine took the first one's device", other)
	}
	code, _, _ := m.Pair(DefaultTTL)
	if _, _, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: "copy", Kind: "mac", Node: "n1", Machine: "hw9"}); err == nil {
		t.Fatal("another machine with a copied node id took the node")
	}
	m.Self = "n3"
	if _, own := join("Mini again", "n4", "hw2"); own.Node == "n3" {
		t.Fatal("a join took the master's own node by its machine", own)
	}
}

// A code the daemon does not hold is refused in words a person reads.
func TestADeadCodeSaysSo(t *testing.T) {
	m := New(NewMemStore())
	_, _, err := m.Redeem("NOT-A-CODE", "p", "", "", "h")
	var e *rpc.Error
	if !errors.As(err, &e) || e.Message != NoLongerValid {
		t.Fatal(err)
	}
}

// The owner renames a device by its id or its name; the name is trimmed, one line of 1 to 40 characters, no other device's, and a
// rejoin of the machine keeps it.
func TestADeviceIsRenamedAndARejoinKeepsTheName(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := New(SQLStore{DB: db})
	join := func(name, node string) Device {
		t.Helper()
		code, _, _ := m.Pair(DefaultTTL)
		_, d, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: name, Kind: "mac", Node: node, Machine: "hw-" + node})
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
	_, first, err := EnsureOwn(db, "self", "Computer", "mac", "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := New(SQLStore{DB: db}).Rename(first, "Studio", nil, nil); err != nil {
		t.Fatal(err)
	}
	_, again, err := EnsureOwn(db, "self", "Computer", "mac", "", time.Now())
	var name string
	if err != nil || again == first || db.QueryRow("SELECT name FROM devices WHERE id = ?", again).Scan(&name) != nil || name != "Studio" {
		t.Fatalf("%s %s %q %v", first, again, name, err)
	}
}
