package daemon

import (
	"context"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/actor"
)

const inviteCheckEvery = 10 * time.Second

func (d *Daemon) wakeInvites() {
	select {
	case d.inviteWake <- struct{}{}:
	default:
	}
}

func (d *Daemon) invitesLoop() {
	defer d.wg.Done()
	var since int64
	var failed bool
	for {
		next, again, err := d.checkInvites(since)
		if err != nil && !failed {
			d.cfg.Log("people: could not check invite acceptances: %v", err)
		}
		failed = err != nil
		since = next
		var tick <-chan time.Time
		if again {
			tick = time.After(inviteCheckEvery)
		}
		select {
		case <-d.stop:
			return
		case <-d.inviteWake:
		case <-tick:
		}
	}
}

// checkInvites reads membership only while there are unresolved invites. The first read also checks expired
// rows, in case someone accepted while the daemon was down. Later reads cover expiry since the last read.
func (d *Daemon) checkInvites(since int64) (int64, bool, error) {
	now := time.Now().Unix()
	ids, err := team.UnjoinedInvites(d.db, since)
	if err != nil {
		return since, true, err
	}
	pending := make(map[string]int64, len(ids))
	for _, id := range ids {
		person := actor.Key(actor.Person, id)
		if _, accepted := accountsrv.PersonAccount(d.cfg.Home, person); !accepted {
			pending[person] = id
		}
	}
	if len(pending) == 0 {
		return since, false, nil
	}
	grant, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !grant.Owner {
		return since, false, nil
	}
	members, err := accountsrv.New(grant.Server).Members(grant.Key)
	if err != nil {
		return since, true, err
	}
	d.joinMu.Lock()
	defer d.joinMu.Unlock()
	if current, ok := accountsrv.Load(d.cfg.Home); !ok || current != grant {
		return since, true, nil
	}
	for _, member := range members {
		if id, ok := pending[member.Person]; ok && member.Email != "" {
			if err := d.acceptInvite(id, member); err != nil {
				return since, true, err
			}
		}
	}
	return now, true, nil
}

// acceptInvite runs under joinMu, which orders the protected record with link reissue, join and removal.
func (d *Daemon) acceptInvite(id int64, member accountsrv.Member) error {
	tx, err := d.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	invited, err := team.Invited(tx, id)
	if err != nil || !invited {
		return err
	}
	if name := accountsrv.ProfileName(member.Name); name != "" {
		if err := team.NameInvitee(tx, id, name, member.Email); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	member.Provider = accountsrv.KnownProvider(member.Provider)
	if err := accountsrv.KeepPersonAccount(d.cfg.Home, member.Person, member.Account); err != nil {
		return err
	}
	d.forgetInviteLink(member.Person)
	d.peopleAccountChanged()
	return nil
}
