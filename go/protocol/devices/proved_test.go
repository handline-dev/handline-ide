package devices

import (
	"testing"
	"time"

	"github.com/handline/handline/go/kit/owners"
)

// memKept is the protected store in memory.
type memKept map[string]string

func (k memKept) Get(ns, name string) (string, bool) { v, ok := k[ns+"/"+name]; return v, ok }
func (k memKept) Put(ns, name, v string) error       { k[ns+"/"+name] = v; return nil }
func (k memKept) Delete(ns, name string) error       { delete(k, ns+"/"+name); return nil }

func login(m *Manager, token string) (person string, ok bool) {
	_, _, person, _, ok, _ = m.Login(token, "", nil)
	return person, ok
}

// A device is paired only through its record in the protected store: a real pairing logs in, a row put straight into the store with a
// token of its maker's choosing does not, a row whose person was changed in the store still logs in as its record's person, and a
// revoke drops the record.
func TestADeviceLogsInOnlyThroughItsPairingRecord(t *testing.T) {
	s, kept := NewMemStore(), memKept{}
	m := NewProved(s, kept)
	c, _, _, _, _ := m.PairOn(time.Minute, "", "p2")
	token, d, err := redeem(m, c, "phone", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if person, ok := login(m, token); !ok || person != "p2" {
		t.Fatalf("a real pairing logs in as its person: %q %v", person, ok)
	}

	forged := "hld_chosen-by-an-agent"
	if err := s.Add(Device{ID: "dev_forged", Name: "forged"}, hashOf(forged)); err != nil {
		t.Fatal(err)
	}
	if known, _ := m.Know(forged); known {
		t.Error("a device row with no pairing record is known")
	}
	if _, ok := login(m, forged); ok {
		t.Error("a device row with no pairing record logs in")
	}

	moved := s.byID[d.ID]
	moved.Person = "p1"
	s.byID[d.ID] = moved
	if person, ok := login(m, token); !ok || person != "p2" {
		t.Errorf("the record, not the row, says whose the device is: %q %v", person, ok)
	}

	if found, err := m.Revoke(d.ID); !found || err != nil {
		t.Fatal(found, err)
	}
	if _, kept := kept.Get(PairingsNS, d.ID); kept {
		t.Error("a revoke leaves the pairing record")
	}
	if err := s.Add(Device{ID: d.ID, Person: "p2"}, hashOf(token)); err != nil {
		t.Fatal(err)
	}
	if _, ok := login(m, token); ok {
		t.Error("a revoked device put back in the store logs in")
	}
}

// An owner role is proved by its record only: the first owner always, another person once made owner, never one the store calls owner.
func TestAnOwnerRoleIsProvedOnlyByItsRecord(t *testing.T) {
	kept := memKept{}
	m := NewProved(NewMemStore(), kept)
	if !m.Owner("p1") || m.Owner("p2") {
		t.Fatal("only the first owner is an owner with no record")
	}
	if err := owners.Keep(kept, "p2", "owner"); err != nil || !m.Owner("p2") {
		t.Fatal("a recorded owner", err)
	}
	if err := owners.Keep(kept, "p2", "member"); err != nil || m.Owner("p2") {
		t.Fatal("a member again", err)
	}
}

// A machine joins again only as the person its record names: a row moved to another person in the store gives them no machine.
func TestAMachineJoinsAgainOnlyAsItsRecordsPerson(t *testing.T) {
	s, kept := NewMemStore(), memKept{}
	m := NewProved(s, kept)
	c, _, _, _, _ := m.PairOn(time.Minute, "", "p1")
	if _, _, err := redeem(m, c, "studio", "mac", "n-studio", ""); err != nil {
		t.Fatal(err)
	}
	for id, d := range s.byID {
		d.Person = "p2"
		s.byID[id] = d
	}
	c, _, _, _, _ = m.PairOn(time.Minute, "", "p2")
	if token, _, err := redeem(m, c, "studio", "mac", "n-studio", ""); err == nil {
		if person, ok := login(m, token); ok {
			t.Fatalf("another person's machine joined again as %q", person)
		}
		t.Fatal("refused as joined already, with no token", err)
	} else if gateOf(t, err) != "already_joined" {
		t.Fatal(err)
	}
}
