package daemon

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/peoplewrites"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// JoinPage is where a person invite link opens to accept the invitation.
const JoinPage = "https://handline.dev/join/"

// invitePerson makes person's invite at the account server and its link: the join page with the ticket, and in the fragment, which
// the server never sees, who invites, their Town appearance (look), the cluster's name, the role person is invited as, until when
// the invite works (unix seconds) and the account server when it is not Handline's own.
func (d *Daemon) invitePerson(person, inviter, role string, inviterID int64) (string, time.Time, error) {
	d.joinMu.Lock()
	defer d.joinMu.Unlock()
	_, id, _ := actor.Parse(person)
	invited, err := team.Invited(d.db, id)
	if err != nil {
		return "", time.Time{}, err
	}
	if _, accepted := accountsrv.PersonAccount(d.cfg.Home, person); !invited || accepted {
		return "", time.Time{}, rpc.Refused("this invite has already been accepted or cancelled", "invite", "")
	}
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return "", time.Time{}, rpc.Refused("sign in first: an invite link works from anywhere through the account server", "signin", "")
	}
	look, err := team.PersonLook(d.db, inviterID)
	if err != nil {
		return "", time.Time{}, err
	}
	ticket, exp, err := accountsrv.New(k.Server).Invite(k.Key, person)
	if err != nil {
		return "", time.Time{}, rpc.Refused("the account server made no invite: "+err.Error(), "signin", "")
	}
	q := url.Values{"from": {inviter}, "cluster": {settingsreg.ClusterName(d.db)}, "role": {role}, "until": {strconv.FormatInt(exp, 10)}}
	if look != nil {
		q.Set("look", look.Text())
	}
	if k.Server != accountsrv.Production {
		q.Set("as", k.Server)
	}
	u, err := url.Parse(JoinPage + url.PathEscape(ticket))
	if err != nil {
		return "", time.Time{}, err
	}
	u.RawFragment = q.Encode()
	u.Fragment, _ = url.PathUnescape(u.RawFragment)
	if err := accountsrv.KeepInviteLink(d.cfg.Home, person, u.String()); err != nil {
		d.cfg.Log("people: the invite link of %s was not kept: %v", person, err)
		return "", time.Time{}, rpc.Refused("the invite link could not be kept: try again", "invite", "")
	}
	if err := team.KeepInviteExpiry(d.db, id, exp); err != nil {
		return "", time.Time{}, err
	}
	d.wakeInvites()
	return u.String(), time.Unix(exp, 0), nil
}

func (d *Daemon) forgetInviteLink(person string) {
	if err := accountsrv.ForgetInviteLink(d.cfg.Home, person); err != nil {
		d.cfg.Log("people: the invite link of %s was not dropped: %v", person, err)
	}
}

// personLeaves takes person out of the cluster at the account server, asked again until it is done, the daemon stops or this master
// leaves the cluster.
func (d *Daemon) personLeaves(person string) {
	d.joinMu.Lock()
	d.forgetInviteLink(person)
	if err := accountsrv.ForgetPersonAccount(d.cfg.Home, person); err != nil {
		d.cfg.Log("people: the account of %s was not dropped: %v", person, err)
	}
	d.joinMu.Unlock()
	if d.deviceAsks != nil {
		d.deviceAsks.endPerson(person)
	}
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return
	}
	go func() {
		c := accountsrv.New(k.Server)
		for wait := time.Second; ; wait = min(2*wait, time.Minute) {
			err := c.RemoveMember(k.Key, person)
			if err == nil {
				return
			}
			if accountsrv.Refused(err) { // asking again does not change it (this machine is no owner there now)
				d.cfg.Log("people: the account server refused to remove %s: %v", person, err)
				return
			}
			if wait == time.Second {
				d.cfg.Log("people: %s was not removed at the account server, which is asked again: %v", person, err)
			}
			select {
			case <-d.stop:
				return
			case <-time.After(wait):
			}
			now, ok := accountsrv.Load(d.cfg.Home)
			if !ok || now.Server != k.Server || now.Cluster != k.Cluster {
				return
			}
			k = now
		}
	}()
}

// leaveRemoved asks the account server again to remove each removed person, as person.remove did: a removal it had not taken when
// the daemon stopped is not lost. One already gone there is no error.
func (d *Daemon) leaveRemoved() {
	if k, ok := accountsrv.Load(d.cfg.Home); !ok || !k.Owner {
		return
	}
	ids, err := team.RemovedPeople(d.db)
	if err != nil {
		d.cfg.Log("people: the removed people were not read: %v", err)
		return
	}
	for _, id := range ids {
		d.personLeaves(actor.Key(actor.Person, id))
	}
}

// logOutRemoved drops the GitHub connection and logs out the AI accounts each removed person still has, as person.remove did: a logout not finished when the daemon
// stopped is not lost.
func (d *Daemon) logOutRemoved() {
	ids, err := team.RemovedPeople(d.db)
	if err != nil {
		d.cfg.Log("people: the removed people were not read: %v", err)
		return
	}
	for _, id := range ids {
		key := actor.Key(actor.Person, id)
		if err := github.Drop(d.cfg.Home, key); err != nil {
			d.cfg.Log("people: the GitHub connection of %s was not dropped: %v", key, err)
		}
		if accts, err := team.AccountsOf(d.db, key); err != nil {
			d.cfg.Log("people: the accounts of %s were not read: %v", key, err)
		} else if len(accts) > 0 {
			d.personLogsOut(key)
		}
	}
}

// registerJoin adds person.join: the call of a device that signed in with a person invite, through the relay, which the account server
// bound to that person. The first iPhone supplies its chosen name; later devices need approval from a paired device.
func (d *Daemon) registerJoin(s *rpc.Server) {
	s.Register("person.join", rpc.Method{Unkept: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		peer, ok := strings.CutPrefix(c.Remote, "relay:")
		if c.Door != rpc.RelayDoor || !ok || peer == "" || c.PeerKey == "" || d.dev == nil {
			return nil, notInvited()
		}
		device, _ := p["device_name"].(string)
		if device = strings.TrimSpace(device); device == "" {
			return nil, rpc.BadRequestError("device_name is how this device is listed", "device_name", rpc.InvalidParams)
		}
		kind, _ := p["kind"].(string)
		node, _ := p["node"].(string)
		machine, _ := p["machine"].(string)
		kind, machine, err := devices.JoinShape(kind, node, machine)
		if err != nil {
			return nil, err
		}
		d.joinMu.Lock() // only one join can find that the person has no paired device
		defer d.joinMu.Unlock()
		k, signed, err := d.invited(peer, c.PeerKey)
		if err != nil {
			return nil, err
		}
		person := signed.Person
		was, err := team.JoinedDevice(d.db, peer, person) // the device this one joined as before: replaced while unused, so one sign-in is one device
		if err != nil {
			return nil, err
		}
		paired, err := d.dev.Devices()
		if err != nil {
			return nil, err
		}
		for _, device := range paired {
			if was == "" && device.Person == person {
				return nil, rpc.Refused("This account already has a device here. Approve this one from it, or add it with a pairing code from it.", "approval", "")
			}
			// A pairing that has said hello uses its token: the registration alone, which anything on its relay session speaks for,
			// takes no new one. Only a join whose token never arrived is replaced.
			if device.ID == was && device.LastSeen != nil {
				return nil, rpc.Refused("This device has joined already. Add it again with a pairing code from a paired device, or remove it there and join again.", "approval", "")
			}
		}
		name, look, err := d.profileToGive(person, kind, p)
		if err != nil {
			return nil, err
		}
		token, dv, replaced, err := d.dev.JoinAs(person, devices.Redeeming{Name: device, Kind: kind, Node: node, Machine: machine,
			Remote: c.Remote, Replaces: was, EncPub: c.PeerKey, AccountDevice: peer})
		if err != nil {
			return nil, err
		}
		// Finish the profile once the device is theirs. A join that pairs nothing leaves the invite open.
		email, _ := p["email"].(string)
		if email == "" {
			email = signed.Email
		}
		handle, err := d.joinName(person, name, email, look)
		if err != nil {
			return nil, err
		}
		d.forgetInviteLink(person)
		if signed.Email != "" {
			if err := accountsrv.KeepPersonAccount(d.cfg.Home, person, accountsrv.Account{Email: signed.Email, Provider: accountsrv.KnownProvider(signed.Provider)}); err != nil {
				d.cfg.Log("people: the account of %s was not kept: %v", person, err)
			}
		}
		if replaced {
			d.hub.Emit("device.revoked", map[string]any{"device": was}, nil, "device "+was+" replaced by "+dv.ID)
		}
		d.hub.Emit("device.paired", d.dev.Row(dv), nil, dv.Name+" joined")
		var nodeOf any
		if dv.Node != "" {
			nodeOf = dv.Node
		}
		return map[string]any{"accepted": true, "person": person, "handle": handle, "token": token, "device": dv.ID, "node": nodeOf,
			"relay": map[string]any{"server": k.Server, "device": peer, "keys": d.relayKeys()}}, nil
	}})
}

func notInvited() error {
	return rpc.Refused("This device has no invite to this cluster: open the invite link again", "invite", "")
}

// invited is the relay device peer as the account server lists it, bound to a person by their invite, whose key the device proved;
// refused when it is no invited person's device of this cluster, or the person was removed.
func (d *Daemon) invited(peer, key string) (accountsrv.Kept, accountsrv.Device, error) {
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return k, accountsrv.Device{}, notInvited()
	}
	ds, err := accountsrv.New(k.Server).Devices(k.Key)
	if err != nil {
		return k, accountsrv.Device{}, rpc.Refused("the account server did not answer: try again", "signin", "")
	}
	for _, a := range ds {
		if a.ID != peer {
			continue
		}
		if a.Owner || actor.KindOf(a.Person) != actor.Person || a.EncPub != key {
			return k, accountsrv.Device{}, notInvited()
		}
		_, id, _ := actor.Parse(a.Person)
		if removed, err := team.Removed(d.db, id); errors.Is(err, team.ErrNoPerson) || removed {
			return k, accountsrv.Device{}, notInvited()
		} else if err != nil {
			return k, accountsrv.Device{}, err
		}
		return k, a, nil
	}
	return k, accountsrv.Device{}, notInvited()
}

// profileToGive takes the first device's look and, for an iPhone or an unnamed invitee, its name.
func (d *Daemon) profileToGive(person, kind string, p map[string]any) (string, string, error) {
	_, id, _ := actor.Parse(person)
	_, handle, err := team.Named(d.db, id)
	if err != nil {
		return "", "", err
	}
	if handle != "" {
		invited, err := team.Invited(d.db, id)
		if err != nil || !invited {
			return "", "", err
		}
	}
	var name string
	if handle == "" || kind == "ios" {
		name, err = peoplewrites.Name(p)
		if err != nil {
			return "", "", err
		}
	}
	if value, present := p["look"]; present {
		text, ok := value.(string)
		if !ok {
			return "", "", rpc.BadRequestError(team.PersonLookRule, "look", rpc.InvalidParams)
		}
		if text != "" {
			look, ok := team.ParsePersonLook(text)
			if !ok {
				return "", "", rpc.BadRequestError(team.PersonLookRule, "look", rpc.InvalidParams)
			}
			return name, look.Text(), nil
		}
	}
	preset := rpc.LookPeople[rand.IntN(len(rpc.LookPeople))]
	return name, (team.Look{Head: preset.Head, Top: preset.Top, Bottom: preset.Bottom}).Text(), nil
}

// joinName gives a first device's profile to person, and answers their handle.
func (d *Daemon) joinName(person, name, email, look string) (string, error) {
	_, id, _ := actor.Parse(person)
	if name == "" && look == "" {
		_, handle, err := team.Named(d.db, id)
		return handle, err
	}
	tx, err := d.db.BeginTx(context.Background(), nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }() // after the commit it does nothing
	_, handle, err := team.Named(tx, id)
	if err != nil {
		return "", err
	}
	if name != "" {
		handle, err = team.NamePerson(tx, id, name, email)
	} else {
		err = team.EndInvite(tx, id)
	}
	if err != nil {
		return "", err
	}
	if current, err := team.PersonLook(tx, id); err != nil {
		return "", err
	} else if current == nil {
		if err := team.SetPersonLook(tx, id, look); err != nil {
			return "", err
		}
	}
	return handle, tx.Commit()
}
