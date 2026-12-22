package devices

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/owners"
)

// Kept is the protected store (go/kit/protected): what only the daemon writes, out of an agent session's reach. Every agent can write the
// database, so a device row or a person's role there proves nothing: a pairing and an owner role are proved here.
type Kept interface {
	Get(namespace, name string) (string, bool)
	Put(namespace, name, value string) error
	Delete(namespace, name string) error
}

const (
	// PairingsNS keeps one record per paired device, by its id: its token's hash and its person. It is where pairings go only while no
	// generation is kept; a fill (NewGeneration) starts a namespace of its own.
	PairingsNS = "pairings"
	// GenerationNS and GenerationName keep the namespace the pairings are in now. A store with none has not been filled from its board;
	// a takeover drops it, so the pairings of the board it took over replace every record kept before, which no one reads again.
	GenerationNS   = "pairing"
	GenerationName = "generation"
)

// Generation is the namespace the pairings are kept in now, and whether one was kept.
func Generation(k Kept) (string, bool) {
	v, ok := k.Get(GenerationNS, GenerationName)
	if !ok || !strings.HasPrefix(v, PairingsNS+"-") {
		return PairingsNS, false
	}
	return v, true
}

// NewGeneration is a namespace for a new generation of pairings, to fill before it is made the one in use (UseGeneration).
func NewGeneration() string { return PairingsNS + "-" + random(8) }

// UseGeneration makes ns the namespace the pairings are kept in.
func UseGeneration(k Kept, ns string) error { return k.Put(GenerationNS, GenerationName, ns) }

type pairing struct {
	Hash   string `json:"hash"`
	Person string `json:"person"`
}

// KeepPairing records device id as paired with the token whose hash is hash, as person's.
func KeepPairing(k Kept, id, hash, person string) error {
	ns, _ := Generation(k)
	return KeepPairingIn(k, ns, id, hash, person)
}

// KeepPairingIn is KeepPairing in namespace ns.
func KeepPairingIn(k Kept, ns, id, hash, person string) error {
	b, err := json.Marshal(pairing{Hash: hash, Person: person})
	if err != nil {
		return err
	}
	return k.Put(ns, id, string(b))
}

// DropPairing drops device id's record.
func DropPairing(k Kept, id string) error {
	ns, _ := Generation(k)
	return k.Delete(ns, id)
}

func pairingOf(k Kept, id string) (pairing, bool) {
	ns, _ := Generation(k)
	raw, ok := k.Get(ns, id)
	if !ok {
		return pairing{}, false
	}
	var p pairing
	if json.Unmarshal([]byte(raw), &p) != nil || p.Hash == "" {
		return pairing{}, false
	}
	return p, true
}

// PairingBelongsTo checks the board's device and token hash against the protected pairing.
func PairingBelongsTo(k Kept, id, hash, person string) bool {
	rec, ok := pairingOf(k, id)
	return ok && rec.Hash == hash && rec.Person == person
}

// Proved is a Store whose devices a token finds only through their pairing record in Kept: a row of the database with no record, or
// with another token's hash, is not paired, and the record, not the row, says whose the device is. Pairing, joining again and revoking
// keep the record with the row.
type Proved struct {
	Store
	Kept Kept
}

var _ Store = Proved{}

func (p Proved) ByTokenHash(hash string) (Device, bool, error) {
	d, ok, err := p.Store.ByTokenHash(hash)
	if !ok || err != nil {
		return Device{}, false, err
	}
	rec, kept := pairingOf(p.Kept, d.ID)
	if !kept || rec.Hash != hash {
		return Device{}, false, nil
	}
	d.Person, d.Role = rec.Person, "member"
	if owners.Proved(p.Kept, rec.Person) {
		d.Role = "owner"
	}
	return d, true, nil
}

// List is the store's devices, each recorded one as its record's person's: whose a device is decides who revokes and switches it, and
// whose devices go when a person is removed.
func (p Proved) List() ([]Device, error) {
	ds, err := p.Store.List()
	if err != nil {
		return nil, err
	}
	for i, d := range ds {
		if rec, ok := pairingOf(p.Kept, d.ID); ok {
			ds[i].Person, ds[i].Role = rec.Person, "member"
			if owners.Proved(p.Kept, rec.Person) {
				ds[i].Role = "owner"
			}
		}
	}
	return ds, nil
}

// keep records the device the store just gave hash, as person's ("" for the person its row names). Unrecorded, the row is taken out
// again: it would only be refused.
func (p Proved) keep(id, hash, person string) error {
	if person == "" {
		d, ok, err := p.Store.ByTokenHash(hash)
		if err != nil || !ok {
			return errors.Join(err, errors.New("the device just paired is not in the store"))
		}
		person = d.Person
	}
	if err := KeepPairing(p.Kept, id, hash, person); err != nil {
		_, derr := p.Store.Delete(id)
		return errors.Join(err, derr)
	}
	return nil
}

func (p Proved) pairingPerson(person string) string {
	if person != "" {
		return person
	}
	if founder, ok := owners.Founder(p.Kept); ok {
		return founder
	}
	return actor.OwnerKey
}

func (p Proved) AddReplacing(d Device, tokenHash, replaces string) (bool, error) {
	d.Person = p.pairingPerson(d.Person)
	// A record with no row is inert. A committed machine with no record cannot join again.
	if err := KeepPairing(p.Kept, d.ID, tokenHash, d.Person); err != nil {
		return false, err
	}
	replaced, err := p.Store.AddReplacing(d, tokenHash, replaces)
	if err != nil {
		return false, errors.Join(err, DropPairing(p.Kept, d.ID))
	}
	if replaced {
		if err := DropPairing(p.Kept, replaces); err != nil {
			return false, err
		}
	}
	return replaced, nil
}

// Rejoin keeps the machine's record under its new token, only when its record says it is the machine of the person whose code it redeemed
// (the founder's, for the owner's code). The store picks the machine by its rows, so one whose record says otherwise is refused as joined
// already: its new token is not recorded, and neither token logs in until it joins as its own person.
func (p Proved) Rejoin(d Device, tokenHash, self string) (Device, bool, error) {
	d.Person = p.pairingPerson(d.Person)
	if d.RecoverDevice != "" {
		rec, ok := pairingOf(p.Kept, d.RecoverDevice)
		if !ok || rec.Person != d.Person {
			return Device{}, false, ErrAlreadyJoined
		}
	}
	got, found, err := p.Store.Rejoin(d, tokenHash, self)
	if !found || err != nil {
		return got, found, err
	}
	rec, ok := pairingOf(p.Kept, got.ID)
	if !ok || rec.Person != d.Person {
		return Device{}, false, ErrAlreadyJoined
	}
	if err := KeepPairing(p.Kept, got.ID, tokenHash, rec.Person); err != nil {
		return Device{}, false, err
	}
	got.Person = rec.Person
	return got, true, nil
}

// Delete drops the record before the row: a device whose record could not be dropped stays listed, to be revoked again.
func (p Proved) Delete(id string) (bool, error) {
	if err := DropPairing(p.Kept, id); err != nil {
		return false, err
	}
	return p.Store.Delete(id)
}

// ProvedOwn is Proved for the master's own device (EnsureOwn).
type ProvedOwn struct {
	Proved
	Own OwnStore
}

// KeepOwn keeps the own device only while its record proves the kept token; else it makes a new one, recorded.
func (p ProvedOwn) KeepOwn(d Device, keptHash, tokenHash string) (string, bool, error) {
	device, kept, err := p.Own.KeepOwn(d, keptHash, tokenHash)
	if err != nil {
		return "", false, err
	}
	if kept {
		if rec, ok := pairingOf(p.Kept, device); ok && rec.Hash == keptHash {
			return device, true, nil
		}
		if err := DropPairing(p.Kept, device); err != nil {
			return "", false, err
		}
		if device, _, err = p.Own.KeepOwn(d, "", tokenHash); err != nil {
			return "", false, err
		}
	}
	return device, false, p.keep(device, tokenHash, "")
}
