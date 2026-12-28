package db

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/devices"
)

// A push token is kept on the device's row and listed as push; a new one replaces it; revoking the device drops it with the row.
func TestAPushTokenIsKeptOnTheRowAndGoesWithIt(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := devices.New(DeviceStore{DB: db})
	code := pair(m)
	token, d, err := redeem(m, code, "phone", "")
	if err != nil {
		t.Fatal(err)
	}
	push := func() any {
		t.Helper()
		rows, err := m.List("", "", nil)
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		return rows[0]["push"]
	}
	if push() != false {
		t.Fatal("a device that gave no token has push")
	}
	if found, err := m.SetPush(d.ID, devices.Push{Platform: "apns", Token: "old"}); !found || err != nil {
		t.Fatal(found, err)
	}
	if got, _ := m.ByToken(token); got.Push == nil || *got.Push != (devices.Push{Platform: "apns", Token: "old"}) {
		t.Fatalf("the token is read back with its platform: %+v", got.Push)
	}
	if found, err := m.SetPush(d.ID, devices.Push{Platform: "apns", Token: "new", Sandbox: true}); !found || err != nil {
		t.Fatal(found, err)
	}
	if push() != true {
		t.Fatal("a device that gave a token has no push")
	}
	got, _ := m.ByToken(token)
	if got.Push == nil || *got.Push != (devices.Push{Platform: "apns", Token: "new", Sandbox: true}) {
		t.Fatalf("the newest token replaces the one before: %+v", got.Push)
	}
	if found, err := m.SetPush("dev_gone", devices.Push{Platform: "apns", Token: "x"}); found || err != nil {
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

// A phone's public key is kept from its pairing and replaced by a later one; its notice switches are on until it turns one off.
func TestAPhonesKeyAndNoticeSwitchesAreKept(t *testing.T) {
	store := DeviceStore{DB: storetest.Open(t)}
	m := devices.New(store)
	code, _, _, _, _ := m.PairOn(devices.DefaultTTL, "", "")
	token, d, _, _, err := m.RedeemReplacing(devices.Redeeming{Code: code, Name: "phone", Kind: "ios", EncPub: "K1"})
	if err != nil {
		t.Fatal(err)
	}
	kept := func() devices.Device {
		got, _ := m.ByToken(token)
		return got
	}
	if got := kept(); got.EncPub != "K1" || got.TokenHash == "" || !reflect.DeepEqual(got.Notices, defaultNotices) || !reflect.DeepEqual(d.Notices, got.Notices) {
		t.Fatalf("%+v", got)
	}
	s := DeviceStore{DB: storetest.Open(t)}
	if ok, err := s.SetNotices("dev_gone", devices.Notices{}); ok || err != nil {
		t.Fatal(ok, err)
	}
	off := false
	told := 0
	emit := func(string, map[string]any, map[string]any, string) { told++ }
	every, days, zone := 60, []int{0, 6}, "Asia/Seoul"
	hours := devices.QuietHours{On: true, From: "23:00", To: "07:30"}
	level, kinds := devices.LevelCustom, []string{"decide", "done"}
	if _, err := m.SetNotices(d.ID, devices.NoticePatch{Replies: &off, Level: &level, Kinds: &kinds, Every: &every, QuietDays: &days, QuietHours: &hours, TZ: &zone}, nil, emit); err != nil {
		t.Fatal(err)
	}
	chosen := devices.Notices{Replies: false, Level: level, Kinds: kinds, Every: 60, QuietDays: days, QuietHours: hours, TZ: zone}
	// A phone that held nothing and now holds is told up to this change: what was open before it was not held for it.
	if got := kept(); !reflect.DeepEqual(got.Notices, withTold(chosen, got.Notices.ToldUntil)) || got.Notices.ToldUntil == 0 || got.EncPub != "K1" || told != 1 {
		t.Fatalf("%+v told %d", got, told)
	}
	until := kept().Notices.ToldUntil
	if err := store.SetToldUntil(d.ID, until-5); err != nil || kept().Notices.ToldUntil != until {
		t.Fatalf("the time it was told up to went back: %d %v", kept().Notices.ToldUntil, err)
	}
	if err := store.SetToldUntil(d.ID, until+5); err != nil || kept().Notices.ToldUntil != until+5 {
		t.Fatalf("told up to %d %v", kept().Notices.ToldUntil, err)
	}
	code, _, _, _, _ = m.PairOn(devices.DefaultTTL, "", "")
	var replaced bool
	token, _, _, replaced, err = m.RedeemReplacing(devices.Redeeming{Code: code, Name: "phone", Kind: "ios", EncPub: "K2", Replaces: d.ID})
	if got := kept(); err != nil || !replaced || !reflect.DeepEqual(got.Notices, withTold(chosen, 0)) || got.EncPub != "K2" {
		t.Fatalf("paired again: %+v %v %v", got, replaced, err)
	}
}

func TestReplacementKeepsTheAccountRegistrationWhenReused(t *testing.T) {
	store := DeviceStore{DB: storetest.Open(t), ReplacedRegistration: func(device, registration string) {
		t.Errorf("registration %q of %q was sent for removal", registration, device)
	}}
	old := devices.Device{ID: "dev_old", Name: "phone", AccountDevice: "account-phone"}
	if _, err := store.AddReplacing(old, "old-hash", ""); err != nil {
		t.Fatal(err)
	}
	replacement := devices.Device{ID: "dev_new", Name: "phone", AccountDevice: old.AccountDevice}
	if replaced, err := store.AddReplacing(replacement, "new-hash", old.ID); err != nil || !replaced {
		t.Fatalf("replacement: %v %v", replaced, err)
	}
	if registration, err := AccountDevice(store.DB, replacement.ID); err != nil || registration != old.AccountDevice {
		t.Fatalf("replacement registration: %q %v", registration, err)
	}
}

// A token Apple no longer takes is dropped, but only while it is still the device's: one the device gave since stays.
func TestDroppingAPushTokenSparesANewerOne(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := DeviceStore{DB: db}
	m := devices.New(s)
	code := pair(m)
	token, d, err := redeem(m, code, "phone", "")
	if err != nil {
		t.Fatal(err)
	}
	pushOf := func() *devices.Push {
		got, _ := m.ByToken(token)
		return got.Push
	}
	if found, err := m.SetPush(d.ID, devices.Push{Platform: "apns", Token: "new", Sandbox: true}); !found || err != nil {
		t.Fatal(found, err)
	}
	if err := s.DropPush(d.ID, "old"); err != nil || pushOf() == nil {
		t.Fatalf("a stale token's drop took the newer one: %v %+v", err, pushOf())
	}
	if err := s.DropPush(d.ID, "new"); err != nil || pushOf() != nil {
		t.Fatalf("the token is still kept: %v %+v", err, pushOf())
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
	m := devices.New(DeviceStore{DB: db})
	code := pair(m)
	token, d, err := redeem(m, code, "phone", "ios")
	if err != nil {
		t.Fatal(err)
	}
	code = pair(m)
	_, other, _ := redeem(m, code, "laptop", "")
	row := func(id string) map[string]any {
		t.Helper()
		rows, err := m.List(d.ID, "", nil)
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
	_, _, _, release, _, _ := m.Login(token, at, nil)
	release()
	if r := row(d.ID); r["client"] != at {
		t.Fatal("a client of 200 bytes was not kept")
	}
	_, _, _, release, _, _ = m.Login(token, "app/1.4.0", nil)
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
	m := devices.New(DeviceStore{DB: db})
	code := pair(m)
	token, _, err := redeem(m, code, "phone", "")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := actor.Owner(db)
	if _, _, person, _, ok, _ := m.Login(token, "", nil); err != nil || !ok || person != owner {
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
	m := devices.New(DeviceStore{DB: db})
	redeem := func(person, kind, node, replaces string) (string, devices.Device, bool) {
		t.Helper()
		code, _, _ := m.PairAt(devices.DefaultTTL, devices.Door{}, person)
		token, d, _, replaced, err := m.RedeemReplacing(devices.Redeeming{Code: code, Name: "chrome", Kind: kind, Node: node, Replaces: replaces})
		if err != nil {
			t.Fatal(err)
		}
		return token, d, replaced
	}
	oldToken, old, _ := redeem("", "web", "", "")
	closed := false
	if _, _, _, _, ok, err := m.Login(oldToken, "", func() { closed = true }); !ok || err != nil {
		t.Fatal(ok, err)
	}
	_, theirs, _ := redeem(actor.Key(actor.Person, mia), "web", "", "")
	_, machine, _ := redeem("", "mac", "n0123456789abcdef", "")
	newToken, _, replaced := redeem("", "web", "", old.ID)
	_, oldKnown := m.ByToken(oldToken)
	_, newKnown := m.ByToken(newToken)
	if !replaced || oldKnown || !newKnown || !closed {
		t.Fatalf("the old device stays: replaced %v, old token known %v, closed %v", replaced, oldKnown, closed)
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
	m := devices.New(DeviceStore{DB: db})
	join := func(name, node, machine string) (string, devices.Device) {
		t.Helper()
		code := pair(m)
		token, d, _, _, err := m.RedeemReplacing(devices.Redeeming{Code: code, Name: name, Kind: "mac", Node: node, Machine: machine})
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
	if _, ok := m.ByToken(oldToken); ok {
		t.Fatal("the old token still works")
	}
	if got, ok := m.ByToken(newToken); !ok || got.ID != first.ID {
		t.Fatal("the new token is not the device's", got)
	}
	if _, same := join("Air", "n1", ""); same.ID != first.ID {
		t.Fatal("the same node id did not join again", same)
	}
	if _, other := join("Mini", "n3", "hw2"); other.ID == first.ID || other.Node != "n3" {
		t.Fatal("another machine took the first one's device", other)
	}
	code := pair(m)
	if _, _, _, _, err := m.RedeemReplacing(devices.Redeeming{Code: code, Name: "copy", Kind: "mac", Node: "n1", Machine: "hw9"}); err == nil {
		t.Fatal("another machine with a copied node id took the node")
	}
	m.Self = "n3"
	if _, own := join("Mini again", "n4", "hw2"); own.Node == "n3" {
		t.Fatal("a join took the master's own node by its machine", own)
	}
}

// A machine's share is set by its own person only: another person's change is refused (gate person) and leaves it; "" takes it back to
// its person's default.
func TestShareIsSetByTheMachinesOwnPersonOnly(t *testing.T) {
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []sqltext.SQL{
		"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mina', 'member', 1)",
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_m', 'p2', 'Mina Mac', 'h1', 1)",
		"INSERT INTO nodes(id, person, joined_at, device, working) VALUES('n_m', 2, 1, 'dev_m', 1)",
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	m := devices.New(DeviceStore{DB: db})
	share := func() any {
		t.Helper()
		var v any
		if err := db.QueryRow("SELECT share FROM nodes WHERE id = 'n_m'").Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	team, none := "team", ""
	err = m.SetMachine("n_m", devices.Asker{Person: actor.OwnerKey, Owner: true, Role: "owner"}, devices.NodeSet{Share: &team}, nil, nil)
	if !strings.Contains(fmt.Sprint(err), "only the person whose device it is") || share() != nil {
		t.Fatalf("the owner set another person's share: %v %v", err, share())
	}
	if err := m.SetMachine("n_m", devices.Asker{Person: "p2", Role: "member"}, devices.NodeSet{Share: &team}, nil, nil); err != nil || share() != "team" {
		t.Fatalf("its person's own: %v %v", err, share())
	}
	if err := m.SetMachine("n_m", devices.Asker{Person: "p2", Role: "member"}, devices.NodeSet{Share: &none}, nil, nil); err != nil || share() != nil {
		t.Fatalf("back to the default: %v %v", err, share())
	}
}

var defaultNotices = devices.Notices{Replies: true, Level: devices.LevelNeedsMe, Kinds: slices.Clone(devices.NoticeKinds), QuietHours: devices.DefaultQuietHours}

func withTold(n devices.Notices, until int64) devices.Notices {
	n.ToldUntil = until
	return n
}
