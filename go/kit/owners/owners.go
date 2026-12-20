// Package owners is who is an owner, proved in the protected store. Every agent can write the database, so its people.role is for
// display only: every check that grants an owner something asks here.
package owners

import (
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/protected"
)

// NS keeps "owner" for each person made an owner, by their key.
const NS = "roles"

// Reader reads the protected store, or a stand-in for it.
type Reader interface {
	Get(namespace, name string) (string, bool)
}

// Kept is the protected store, or a stand-in for it.
type Kept interface {
	Reader
	Put(namespace, name, value string) error
	Delete(namespace, name string) error
}

// Keep records person's role: an owner's is kept, a member's is the absence of one.
func Keep(k Kept, person, role string) error {
	if role == "owner" {
		return k.Put(NS, person, "owner")
	}
	return k.Delete(NS, person)
}

// Proved is whether person's owner role is proved in k: the first owner, whom no one demotes or removes, the person the founder key acts
// as, or a recorded owner.
func Proved(k Reader, person string) bool {
	if person == actor.OwnerKey {
		return true
	}
	if founder, ok := Founder(k); ok && founder == person {
		return true
	}
	v, ok := k.Get(NS, person)
	return ok && v == "owner"
}

// Is is Proved in the protected store of home.
func Is(home, person string) bool { return Proved(protected.New(home), person) }

// FounderNS is the folder the founder key is kept in; beside the key, founderPerson keeps the person the key acts as.
const FounderNS = "founder-keys"

const founderPerson = "person"

// Founder is the person the founder key acts as, as kept beside it; false when none is kept.
func Founder(k Reader) (string, bool) {
	v, ok := k.Get(FounderNS, founderPerson)
	return v, ok && v != ""
}

// KeepFounder keeps person as the one the founder key acts as, unless one is kept already.
func KeepFounder(k Kept, person string) error {
	if _, ok := Founder(k); ok {
		return nil
	}
	return k.Put(FounderNS, founderPerson, person)
}
