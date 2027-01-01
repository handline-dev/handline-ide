package daemon

import (
	"context"
	"errors"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	inviteCheckEvery = 10 * time.Second
	memberCheckEvery = 10 * time.Minute
)

func (d *Daemon) wakeInvites() {
	select {
	case d.inviteWake <- struct{}{}:
	default:
	}
	d.wakeRemovals()
}

func (d *Daemon) invitesLoop() {
	defer d.wg.Done()
	var failed bool
	for {
		again, err := d.checkInvites()
		if err != nil && !failed {
			d.cfg.Log("people: could not check invite acceptances: %v", err)
		}
		failed = err != nil
		wait := memberCheckEvery
		if again {
			wait = inviteCheckEvery
		}
		select {
		case <-d.stop:
			return
		case <-d.inviteWake:
		case <-time.After(wait):
		}
	}
}

// checkInvites reads the account server's members when there is something to learn from them: an open invite that may have been
// accepted, or a person who joined through it and may have left there while this computer was off. It answers whether an invite is
// still open, for a closer look.
func (d *Daemon) checkInvites() (bool, error) {
	readAt := time.Now().Unix()
	open, err := team.OpenInvites(d.db)
	if err != nil {
		return true, err
	}
	pending := make(map[string]int64, len(open))
	for id := range open {
		pending[actor.Key(actor.Person, id)] = id
	}
	grant, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !grant.Owner {
		return false, nil
	}
	joinedThere, err := d.joinedThroughInvite(grant.Cluster)
	if err != nil {
		return true, err
	}
	if len(pending) == 0 && len(joinedThere) == 0 {
		return false, nil
	}
	members, err := accountsrv.New(grant.Server).Members(grant.Key)
	if err != nil {
		return len(pending) > 0, err
	}
	d.joinMu.Lock()
	if current, ok := accountsrv.Load(d.cfg.Home); !ok || current != grant {
		d.joinMu.Unlock()
		return true, nil
	}
	again, err := d.stepInvites(members, open, pending, readAt, grant.Cluster)
	d.joinMu.Unlock()
	if err != nil {
		return true, err
	}
	for person, id := range joinedThere { // removal takes joinMu itself
		if !isMemberOf(members, person) {
			if err := d.personLeftThere(person, id); err != nil {
				d.cfg.Log("people: %s who left at the account server was not removed here: %v", person, err)
			}
		}
	}
	return again, nil
}

func isMemberOf(members []accountsrv.Member, person string) bool {
	for _, member := range members {
		if member.Person == person {
			return true
		}
	}
	return false
}

// stepInvites runs under joinMu: each invited person who accepted is accepted, and each whose link ran out is expired. It answers
// whether an invite is still open.
func (d *Daemon) stepInvites(members []accountsrv.Member, open map[int64]int64, pending map[string]int64, readAt int64, cluster string) (bool, error) {
	for _, member := range members {
		if id, ok := pending[member.Person]; ok && member.Email != "" {
			if err := d.acceptInvite(id, member, cluster); err != nil {
				return true, err
			}
			delete(pending, member.Person)
		}
	}
	for person, id := range pending { // not accepted by the time they were read: the link running out now is final
		if open[id] < readAt {
			if _, err := team.StepPerson(d.db, id, team.EventExpired, team.Step{}); err != nil && !errors.Is(err, team.ErrNoStep) {
				return true, err
			}
			delete(pending, person)
		}
	}
	return len(pending) > 0, nil
}

// joinedThroughInvite is the people in the team whose account the account server knows: they joined by an invite, so it lists them while
// they are members. The first owner is not one, and nor is the person who is the last owner.
func (d *Daemon) joinedThroughInvite(cluster string) (map[string]int64, error) {
	ids, err := team.InState(d.db, team.StateJoined)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, id := range ids {
		person := actor.Key(actor.Person, id)
		if person == actor.OwnerKey {
			continue
		}
		if a, ok := accountsrv.PersonAccount(d.cfg.Home, person); ok && a.Cluster == cluster {
			out[person] = id
		}
	}
	return out, nil
}

// acceptInvite runs under joinMu, which orders the protected record with link reissue, join and removal.
func (d *Daemon) acceptInvite(id int64, member accountsrv.Member, cluster string) error {
	tx, err := d.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := team.StepPerson(tx, id, team.EventAccepted, team.Step{}); errors.Is(err, team.ErrNoStep) {
		return nil // cancelled, or joined, since it was read
	} else if err != nil {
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
	member.Cluster = cluster
	if err := accountsrv.KeepPersonAccount(d.cfg.Home, member.Person, member.Account); err != nil {
		return err
	}
	d.forgetInviteLink(member.Person)
	d.peopleAccountChanged()
	return nil
}

// personLeftThere takes person, who left the team at the account server, out of it here.
func (d *Daemon) personLeftThere(person string, id int64) error {
	if d.people == nil {
		return nil
	}
	d.cfg.Log("people: %s is no member at the account server any more, and is removed here", person)
	if err := d.people.Left(id); err != nil {
		var refusal *rpc.Error
		if errors.As(err, &refusal) { // the last owner: kept
			d.cfg.Log("people: %s was kept: %s", person, refusal.Message)
			return nil
		}
		return err
	}
	return nil
}
