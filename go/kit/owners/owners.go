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

// Proved is whether person's owner role is proved in k: the first owner, whom no one demotes or removes, or a recorded owner.
func Proved(k Reader, person string) bool {
	if person == actor.OwnerKey {
		return true
	}
	v, ok := k.Get(NS, person)
	return ok && v == "owner"
}

// Is is Proved in the protected store of home.
func Is(home, person string) bool { return Proved(protected.New(home), person) }
