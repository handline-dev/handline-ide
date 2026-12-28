package daemon

import (
	"errors"
	"strings"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/devices"
)

// keptMap is the protected store in memory.
type keptMap map[string]string

func (k keptMap) Get(ns, name string) (string, bool) { v, ok := k[ns+"/"+name]; return v, ok }
func (k keptMap) Put(ns, name, v string) error       { k[ns+"/"+name] = v; return nil }
func (k keptMap) Delete(ns, name string) error       { delete(k, ns+"/"+name); return nil }

func recorded(kept keptMap, id string) bool {
	ns, _ := devices.Generation(kept)
	_, ok := kept.Get(ns, id)
	return ok
}

const pairingInterrupted = "daemon stopped during pairing"

type pairingWriteStop struct {
	keptMap
	stop func(string)
	id   string
}

func (kept *pairingWriteStop) Put(namespace, name, value string) error {
	kept.id = name
	kept.stop("before record")
	err := kept.keptMap.Put(namespace, name, value)
	kept.stop("after record")
	return err
}

type pairingCommitStop struct {
	devices.Store
	stop func(string)
}

func (store pairingCommitStop) AddReplacing(device devices.Device, hash, replaces string) (bool, error) {
	store.stop("before commit")
	replaced, err := store.Store.AddReplacing(device, hash, replaces)
	if err == nil {
		store.stop("after commit")
	}
	return replaced, err
}

func TestAnInterruptedPairingLetsTheMacJoinAgain(t *testing.T) {
	t.Parallel()
	for _, point := range []string{"before record", "after record", "before commit", "after commit"} {
		t.Run(point, func(t *testing.T) {
			store := dbpkg.DeviceStore{DB: storetest.Open(t)}
			kept := keptMap{}
			stop := func(reached string) {
				if reached == point {
					panic(pairingInterrupted)
				}
			}
			record := &pairingWriteStop{keptMap: kept, stop: stop}
			first := devices.NewProved(pairingCommitStop{Store: store, stop: stop}, record)
			request := devices.Redeeming{Name: "studio", Kind: "mac", Node: "n-studio", Machine: "studio", EncPub: "public-key", AccountDevice: "account-device"}
			func() {
				defer func() {
					if stopped := recover(); stopped != pairingInterrupted {
						t.Fatalf("pairing did not stop at %s: %v", point, stopped)
					}
				}()
				_, _, _, err := first.JoinAs("p1", request)
				t.Fatalf("pairing returned before interruption: %v", err)
			}()

			rows, err := store.List()
			if err != nil {
				t.Fatal(err)
			}
			if want := point != "before record"; recorded(kept, record.id) != want {
				t.Fatalf("pairing record present = %v, want %v", !want, want)
			}
			if point == "after commit" {
				if len(rows) != 1 || rows[0].ID != record.id {
					t.Fatalf("pairing transaction did not commit: %v", rows)
				}
				request.RecoverDevice = record.id
			} else if len(rows) != 0 {
				t.Fatalf("interruption before commit left %d device rows", len(rows))
			}

			restarted := devices.NewProved(store, kept)
			token, joined, _, err := restarted.JoinAs("p1", request)
			if err != nil {
				t.Fatal(err)
			}
			if loggedIn, ok := restarted.ByToken(token); !ok || loggedIn.ID != joined.ID || loggedIn.Person != "p1" {
				t.Fatal("retried device could not log in as the paired person")
			}
			rows, err = store.List()
			if err != nil || len(rows) != 1 || rows[0].ID != joined.ID || !recorded(kept, joined.ID) {
				t.Fatalf("expected one recorded device after retry, got %d rows, err %v", len(rows), err)
			}
		})
	}
}

func TestAnInterruptedReplacementLeavesTheOldRecordInert(t *testing.T) {
	t.Parallel()
	store := dbpkg.DeviceStore{DB: storetest.Open(t)}
	kept := keptMap{}
	manager := devices.NewProved(store, kept)
	request := devices.Redeeming{Name: "phone", Kind: "ios", AccountDevice: "account-device"}
	oldToken, old, _, err := manager.JoinAs("p1", request)
	if err != nil {
		t.Fatal(err)
	}
	first := devices.NewProved(pairingCommitStop{Store: store, stop: func(point string) {
		if point == "after commit" {
			panic(pairingInterrupted)
		}
	}}, kept)
	request.Replaces = old.ID
	func() {
		defer func() {
			if stopped := recover(); stopped != pairingInterrupted {
				t.Fatalf("replacement did not stop after commit: %v", stopped)
			}
		}()
		_, _, _, err := first.JoinAs("p1", request)
		t.Fatalf("replacement returned before interruption: %v", err)
	}()
	rows, err := store.List()
	if err != nil || len(rows) != 1 || rows[0].ID == old.ID || !recorded(kept, rows[0].ID) {
		t.Fatalf("expected only the recorded replacement, got %d rows, err %v", len(rows), err)
	}
	if _, ok := manager.ByToken(oldToken); !recorded(kept, old.ID) || ok {
		t.Fatal("the replaced device should have an inert pairing record")
	}
	request.Replaces = rows[0].ID
	token, joined, replaced, err := manager.JoinAs("p1", request)
	if err != nil || !replaced || recorded(kept, rows[0].ID) {
		t.Fatalf("replacement retry did not clear the interrupted pairing: %v", err)
	}
	if loggedIn, ok := manager.ByToken(token); !ok || loggedIn.ID != joined.ID {
		t.Fatal("replacement retry could not log in")
	}
}

func TestOwnerPairingUsesTheKeptFounderAndDropsARefusedPairing(t *testing.T) {
	t.Parallel()
	database := storetest.Open(t)
	if _, err := database.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kept := keptMap{}
	if err := owners.KeepFounder(kept, "p2"); err != nil {
		t.Fatal(err)
	}
	store := dbpkg.DeviceStore{DB: database}
	proved := devices.Proved{Store: store, Kept: kept}
	device := devices.Device{ID: "dev_studio", Name: "studio", Node: "n-studio"}
	if _, err := proved.AddReplacing(device, "hash-studio", ""); err != nil {
		t.Fatal(err)
	}
	row, found, err := store.ByTokenHash("hash-studio")
	if err != nil || !found || row.Person != "p2" {
		t.Fatalf("owner pairing row: found %v, person %q, err %v", found, row.Person, err)
	}
	loggedIn, found, err := proved.ByTokenHash("hash-studio")
	if err != nil || !found || loggedIn.Person != "p2" || loggedIn.Role != "owner" {
		t.Fatalf("owner pairing record: found %v, person %q, role %q, err %v", found, loggedIn.Person, loggedIn.Role, err)
	}

	device.ID = "dev_duplicate"
	if _, err := proved.AddReplacing(device, "hash-duplicate", ""); !errors.Is(err, devices.ErrAlreadyJoined) {
		t.Fatalf("duplicate machine pairing: %v", err)
	}
	if recorded(kept, device.ID) || !recorded(kept, row.ID) {
		t.Fatal("a refused pairing must drop only its new record")
	}
	rejoined, found, err := proved.Rejoin(device, "hash-rejoined", "")
	if err != nil || !found || rejoined.ID != row.ID || rejoined.Person != "p2" {
		t.Fatalf("owner rejoin: found %v, device %q, person %q, err %v", found, rejoined.ID, rejoined.Person, err)
	}
	if _, found, err := proved.ByTokenHash("hash-rejoined"); err != nil || !found {
		t.Fatalf("the owner device could not log in again: %v", err)
	}
}

// A row that cannot be recorded is left out, and the fill is done all the same: the next start copies nothing.
func TestARowThatCannotBeRecordedDoesNotMakeEveryStartFill(t *testing.T) {
	t.Parallel()
	db := storetest.Open(t)
	store := dbpkg.DeviceStore{DB: db}
	for _, id := range []string{"dev_a", "bad id"} {
		if _, err := store.AddReplacing(devices.Device{ID: id, Name: id, Created: 1}, "hash-"+id, ""); err != nil {
			t.Fatal(err)
		}
	}
	kept := plainKept{keptMap{}}
	if err := fillProved(db, kept); err == nil {
		t.Fatal("a row that cannot be recorded is not named")
	}
	if _, err := store.AddReplacing(devices.Device{ID: "dev_later", Name: "later", Created: 2}, "hash-later", ""); err != nil {
		t.Fatal(err)
	}
	if err := fillProved(db, kept); err != nil {
		t.Fatal(err)
	}
	if !recorded(kept.keptMap, "dev_a") || recorded(kept.keptMap, "dev_later") {
		t.Error("the fill is not done once")
	}
}

// plainKept refuses a name that is not plain, as the protected store does.
type plainKept struct{ keptMap }

func (k plainKept) Put(ns, name, v string) error {
	if strings.ContainsAny(name, " /") {
		return errors.New("not a plain name")
	}
	return k.keptMap.Put(ns, name, v)
}

// The first start copies the board's pairings and owners into the protected store once: rows an agent writes after (a device of its own,
// a person raised to owner, a higher master number) are not copied at the next start. Only a takeover's dropped marker copies again.
func TestTheProtectedStoreIsFilledFromTheBoardOnceAndAgainOnlyAfterATakeover(t *testing.T) {
	t.Parallel()
	db := storetest.Open(t)
	store := dbpkg.DeviceStore{DB: db}
	if _, err := store.AddReplacing(devices.Device{ID: "dev_phone", Name: "phone", Created: 1}, "hash-phone", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'owner', 0), (3, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kept := keptMap{}
	if err := fillProved(db, kept); err != nil {
		t.Fatal(err)
	}
	m := devices.NewProved(store, kept)
	if d, ok := m.ByToken("x"); ok {
		t.Fatal("an unknown token", d)
	}
	if !recorded(kept, "dev_phone") {
		t.Fatal("a device paired before is not copied")
	}
	if !m.Owner("p2") || m.Owner("p3") {
		t.Fatal("the owners are not copied as they were")
	}

	if _, err := store.AddReplacing(devices.Device{ID: "dev_forged", Name: "forged", Created: 2}, "hash-forged", ""); err != nil {
		t.Fatal(err)
	}
	for _, q := range []sqltext.SQL{"UPDATE people SET role = 'owner' WHERE id = 3", "UPDATE nodes SET master_number = master_number + 5"} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if err := fillProved(db, kept); err != nil {
		t.Fatal(err)
	}
	if recorded(kept, "dev_forged") {
		t.Error("a device row written after the fill is copied at the next start")
	}
	if m.Owner("p3") {
		t.Error("a role raised in the board after the fill is copied at the next start")
	}

	if _, err := db.Exec("DELETE FROM devices WHERE id = 'dev_phone'"); err != nil { // revoked on the master taken over from
		t.Fatal(err)
	}
	if err := kept.Delete(devices.GenerationNS, devices.GenerationName); err != nil { // what a takeover does (runner.lead)
		t.Fatal(err)
	}
	if err := fillProved(db, kept); err != nil {
		t.Fatal(err)
	}
	if !recorded(kept, "dev_forged") || !m.Owner("p3") {
		t.Error("a takeover's start does not prove the board it took over")
	}
	if recorded(kept, "dev_phone") {
		t.Error("a device revoked on the board taken over keeps its record")
	}
}

// An agent works for an owner only when the protected store proves its person one: a people.role raised to owner in the database gives
// its agent no owner's Remove.
func TestAnAgentsPersonIsAnOwnerOnlyAsTheProtectedStoreSays(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(70, 'harbor', '/w', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(70, 70, 'bob', 'p2', 1)",
	} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if person, owner, err := d.worksFor("a70"); err != nil || person != "p2" || owner {
		t.Fatalf("a role only the database says: %q %v %v", person, owner, err)
	}
	if err := owners.Keep(protected.New(d.cfg.Home), "p2", "owner"); err != nil {
		t.Fatal(err)
	}
	if _, owner, err := d.worksFor("a70"); err != nil || !owner {
		t.Fatalf("a kept owner: %v %v", owner, err)
	}
}

// The founder key acts as the person kept beside it at the first start, whatever the board's people rows say after: an agent that demotes
// the first person and raises another in the database does not move the founder's calls to that person.
func TestTheFounderKeysPersonIsKeptNotReadFromTheBoard(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	for _, q := range []sqltext.SQL{
		"UPDATE people SET role = 'member' WHERE id = 1",
		"INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)",
	} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if err := keepFounder(d.db, protected.New(d.cfg.Home)); err != nil {
		t.Fatal(err)
	}
	if got, s := d.firstOwner(), d.newServer("local"); got != "p1" || s.Founder() != "p1" {
		t.Fatalf("the founder key acts as %q, its server as %q", got, s.Founder())
	}
	other := keptMap{}
	if err := keepFounder(d.db, other); err != nil {
		t.Fatal(err)
	}
	if who, _ := owners.Founder(other); who != "p2" {
		t.Fatalf("a store with none kept takes the board's first owner then, not %q", who)
	}
}

// A shared device of a person who is not an owner takes the board over: its own protected store has never held the board's trust, so the
// first start as master must prove the owners of the board it restored, not the device's own person, and the owner's paired device
// keeps its record.
func TestASharedDeviceOfANonOwnerTakingTheBoardOverKnowsWhoTheOwnersAre(t *testing.T) {
	t.Parallel()
	db := storetest.Open(t)
	if _, err := db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0), (3, 'Kim', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	store := dbpkg.DeviceStore{DB: db}
	if _, err := store.AddReplacing(devices.Device{ID: "dev_owner_mac", Name: "owner mac", Created: 1, Person: "p1"}, "hash-owner", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddReplacing(devices.Device{ID: "dev_mia_mac", Name: "mia mac", Created: 2, Person: "p2"}, "hash-mia", ""); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir() // the device's own home: its protected store holds nothing of this board
	kept := protected.New(home)
	if err := keepFounder(db, kept); err != nil {
		t.Fatal(err)
	}
	if err := fillProved(db, kept); err != nil {
		t.Fatal(err)
	}
	for person, want := range map[string]bool{"p1": true, "p2": false, "p3": true} {
		if got := owners.Is(home, person); got != want {
			t.Errorf("owners.Is(%s) = %v, want %v", person, got, want)
		}
	}
	proved := devices.Proved{Store: store, Kept: kept}
	m := devices.NewProved(store, kept)
	if d, found, err := proved.ByTokenHash("hash-owner"); err != nil || !found || d.Role != "owner" {
		t.Errorf("the owner's paired device is not proved an owner's: found %v, role %q, err %v", found, d.Role, err)
	}
	if d, found, err := proved.ByTokenHash("hash-mia"); err != nil || !found || d.Role == "owner" {
		t.Errorf("the device's own person is proved an owner: found %v, role %q, err %v", found, d.Role, err)
	}
	if !m.Owner("p1") || m.Owner("p2") {
		t.Error("the device's own person is an owner, or the owner is not")
	}
}
