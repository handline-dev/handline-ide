package daemon

import (
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/actor"
)

const (
	removalRetryAfter   = time.Minute
	removalRefusedAfter = 10 * time.Minute
)

func (d *Daemon) wakeRemovals() {
	select {
	case d.removalWake <- struct{}{}:
	default:
	}
}

// removalsLoop asks the account server to take each person who is removing, again and again until it has: a removal it did not take
// is stored on the person (join_state removing, retry_at) and goes on after a restart, a sign-in or a refusal.
func (d *Daemon) removalsLoop() {
	defer d.wg.Done()
	for {
		wait := d.settleRemovals()
		select {
		case <-d.stop:
			return
		case <-d.removalWake:
		case <-time.After(wait):
		}
	}
}

// settleRemovals makes one pass over what waits on the account server: the sign-in itself, then the people who are removing and the
// registrations of revoked devices. It answers how long to wait for the next.
func (d *Daemon) settleRemovals() time.Duration {
	wait := d.settleSignIn()
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return max(wait, time.Second) // a sign-in wakes it
	}
	c := d.account(k.Server)
	wait = min(wait, d.settlePeople(k, c), d.settleRegistrations(k, c))
	return max(wait, time.Second)
}

// settle asks for one removal: a call that ends it, else what to keep and when to ask again.
func (d *Daemon) settle(what string, remove func() error, done func() error, retry func(reason string, at int64) error) time.Duration {
	err := remove()
	if err == nil {
		if err := done(); err != nil {
			d.cfg.Log("people: the removal of %s was not kept: %v", what, err)
		}
		return removalRefusedAfter
	}
	reason, after := "the account server did not answer", removalRetryAfter
	if accountsrv.Refused(err) {
		reason, after = "the account server refused it", removalRefusedAfter
	}
	d.cfg.Log("people: %s was not removed at the account server, which is asked again: %v", what, err)
	if err := retry(reason, time.Now().Add(after).Unix()); err != nil {
		d.cfg.Log("people: the retry of %s was not kept: %v", what, err)
	}
	return after
}

// stillAsking is whether the pass may go on: the daemon runs, and this main computer is still signed in as it was.
func (d *Daemon) stillAsking(k accountsrv.Kept) bool {
	select {
	case <-d.stop:
		return false
	default:
	}
	now, ok := accountsrv.Load(d.cfg.Home)
	return ok && now == k
}

func (d *Daemon) settlePeople(k accountsrv.Kept, c *accountsrv.Client) time.Duration {
	ids, err := team.InState(d.db, team.StateRemoving)
	if err != nil {
		d.cfg.Log("people: the people being removed were not read: %v", err)
		return removalRetryAfter
	}
	wait := removalRefusedAfter
	for _, id := range ids {
		if !d.stillAsking(k) {
			break
		}
		due, at, err := team.RemovalDue(d.db, id, time.Now().Unix())
		if err != nil {
			d.cfg.Log("people: the removal of %s was not read: %v", actor.Key(actor.Person, id), err)
			continue
		}
		if !due {
			wait = min(wait, time.Until(time.Unix(at, 0)))
			continue
		}
		person := actor.Key(actor.Person, id)
		wait = min(wait, d.settle(person,
			func() error { return c.RemoveMember(k.Key, person) },
			func() error { _, err := team.StepPerson(d.db, id, team.EventRemovedAtServer, team.Step{}); return err },
			func(reason string, at int64) error {
				_, err := team.StepPerson(d.db, id, team.EventRemovalRetry, team.Step{Reason: reason, RetryAt: at})
				return err
			}))
	}
	return wait
}

func (d *Daemon) settleRegistrations(k accountsrv.Kept, c *accountsrv.Client) time.Duration {
	removals, err := dbpkg.RegistrationRemovals(d.db)
	if err != nil {
		d.cfg.Log("relay: the registrations being removed were not read: %v", err)
		return removalRetryAfter
	}
	wait := removalRefusedAfter
	for _, r := range removals {
		if !d.stillAsking(k) {
			break
		}
		if at := time.Unix(r.RetryAt, 0); at.After(time.Now()) {
			wait = min(wait, time.Until(at))
			continue
		}
		wait = min(wait, d.settle("revoked device "+r.Device,
			func() error { return c.RemoveDevice(k.Key, r.AccountDevice) },
			func() error { return dbpkg.RegistrationRemoved(d.db, r.AccountDevice) },
			func(reason string, at int64) error {
				return dbpkg.RetryRegistrationRemoval(d.db, r.AccountDevice, reason, at)
			}))
	}
	return wait
}
