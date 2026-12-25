package daemon

import (
	"database/sql"
	"errors"
	"fmt"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/protocol/devices"
)

// keepFounder keeps the board's first owner as the person the founder key acts as, unless one is kept: once, at the first start that
// keeps it, from the board as it is then, the trust fillProved's copy has. After that no row of the board changes whose the key is.
func keepFounder(db *sql.DB, kept owners.Kept) error {
	if _, ok := owners.Founder(kept); ok {
		return nil
	}
	who, err := actor.Owner(db)
	if errors.Is(err, actor.ErrNoOwner) {
		who = actor.OwnerKey
	} else if err != nil {
		return err
	}
	return owners.KeepFounder(kept, who)
}

// fillProved copies the board's pairings and owner roles into kept, the protected store, unless a generation of pairings is kept there
// already. A store is filled once, when the daemon first starts on a version that proves devices there (the devices paired before need
// no new pairing), and again after a takeover, which drops the generation (runner.lead): the new master proves the devices of the board
// it took over, in a new generation, so no record kept before is read again. Nothing else drops it, so a row an agent writes later is
// never copied. A row that cannot be recorded is left out and named in the error; the generation is used all the same, so the next
// start copies nothing.
func fillProved(db *sql.DB, kept devices.Kept) error {
	if _, filled := devices.Generation(kept); filled {
		return nil
	}
	ds, err := dbpkg.DeviceStore{DB: db}.List()
	if err != nil {
		return err
	}
	roles, err := team.Roles(db)
	if err != nil {
		return err
	}
	ns := devices.NewGeneration()
	var errs []error
	for _, d := range ds {
		person := d.Person
		if person == "" { // a device paired before people had keys is the first owner's
			person = actor.OwnerKey
		}
		if d.TokenHash == "" {
			continue
		}
		if err := devices.KeepPairingIn(kept, ns, d.ID, d.TokenHash, person); err != nil {
			errs = append(errs, fmt.Errorf("device %q: %w", d.ID, err))
		}
	}
	for person, role := range roles {
		if err := owners.Keep(kept, person, role); err != nil {
			errs = append(errs, fmt.Errorf("person %s: %w", person, err))
		}
	}
	if err := devices.UseGeneration(kept, ns); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// startSandboxOn turns the install-wide sandbox default on for an install that has no board yet, unless the founder's switch already
// says something. An install that had a board before keeps what it had: it is the only place a new install is told from an old one.
func startSandboxOn(kept interface {
	Get(namespace, name string) (string, bool)
	Put(namespace, name, value string) error
}) error {
	if _, set := kept.Get("switches", "sandbox_default"); set {
		return nil
	}
	return kept.Put("switches", "sandbox_default", "on")
}
