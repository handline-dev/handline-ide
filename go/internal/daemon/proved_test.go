package daemon

import (
	"errors"
	"strings"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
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

// A row that cannot be recorded is left out, and the fill is done all the same: the next start copies nothing.
func TestARowThatCannotBeRecordedDoesNotMakeEveryStartFill(t *testing.T) {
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
	for _, q := range []string{"UPDATE people SET role = 'owner' WHERE id = 3", "UPDATE nodes SET master_number = master_number + 5"} {
		if _, err := db.Exec(q); err != nil {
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
	d := startNet(t)
	for _, q := range []string{
		"INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(70, 'harbor', '/w', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(70, 70, 'bob', 'p2', 1)",
	} {
		if _, err := d.db.Exec(q); err != nil {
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
	d := startNet(t)
	for _, q := range []string{
		"UPDATE people SET role = 'member' WHERE id = 1",
		"INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)",
	} {
		if _, err := d.db.Exec(q); err != nil {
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
