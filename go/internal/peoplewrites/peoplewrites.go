// Package peoplewrites serves the people methods: an owner invites a person by a link (person.invite, and person.new_link for an invite that ran out or got no link), changes a role
// (person.set_role) and removes a person (person.remove); each person names themself (person.rename), picks their look (person.set_look)
// and leaves (person.leave). The people topic tells each
// change from the table itself.
package peoplewrites

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// Roles are the roles a person has: the owner decides (trust, settings, people, gates), a member gives work, comments, chats and lends.
var Roles = map[string]bool{"owner": true, "member": true}

// maxName bounds a person's display name, in characters.
const maxName = 64

// Env is what the people methods need: the board, the devices (nil with no network listener), and the account server through this
// master, which the daemon gives.
type Env struct {
	DB  *sql.DB
	Dev *devices.Manager
	// Kept is the protected store, where a person's owner role is proved (owners.Keep); nil keeps no role there.
	Kept  devices.Kept
	roles sync.Mutex
	// linking is the people whose new link is being made (holdLink).
	linkMu  sync.Mutex
	linking map[int64]bool
	// Invite makes a person invite at the account server for person, the inviter and the invited role named in its link: the link, and
	// when it expires, which it also keeps on the board. A *rpc.Error refusal when this master is not signed in as an owner machine;
	// nil Invite is never signed in.
	Invite func(person, inviter, role string, inviterID int64) (link string, expires time.Time, err error)
	// Leave takes person out of the cluster at the account server, with their devices and open invites there, asked again until it
	// is done; nothing while this master is not signed in.
	Leave func(person string)
	// Log writes a line to the daemon's log.
	Log func(format string, args ...any)
	// LogOut logs the AI accounts kept for person out of every machine and removes them; nil logs out none.
	LogOut func(person string)
}

// Register adds the people methods.
func Register(s *rpc.Server, e *Env) {
	s.Register("person.invite", rpc.Method{Handler: e.invite, Fresh: e.inviteLink})
	s.Register("person.new_link", rpc.Method{Handler: e.newLink, Fresh: e.freshLink})
	s.Register("person.rename", rpc.Method{Handler: e.rename})
	s.Register("person.set_look", rpc.Method{Handler: e.setLook})
	s.Register("person.set_role", rpc.Method{Handler: e.setRole})
	refresh := func(_ *rpc.Conn, res map[string]any) error {
		key, _ := res["person"].(string)
		return e.removed(key)
	}
	s.Register("person.remove", rpc.Method{Handler: e.remove, Refresh: refresh})
	s.Register("person.leave", rpc.Method{Handler: e.leave, Refresh: refresh})
}

func (e *Env) invite(c *rpc.Conn, p map[string]any) (any, error) {
	role := "member"
	if v, has := p["role"]; has {
		if role, _ = v.(string); !Roles[role] {
			return nil, rpc.BadRequestError("role is owner or member", "role", rpc.InvalidParams)
		}
	}
	if _, err := e.ownName(devices.PersonOf(c)); err != nil {
		return nil, err
	}
	if e.Invite == nil {
		return nil, notSignedIn()
	}
	res, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		id, err := e.invitee(tx, role, time.Now().Unix())
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "person": actor.Key(actor.Person, id)}, nil
	})
	if err != nil {
		return res, err
	}
	key, _ := res["person"].(string)
	return res, e.keepRole(key, role)
}

// keepRole proves person's role in the protected store, where a device's caller takes it from.
func (e *Env) keepRole(person, role string) error {
	if e.Kept == nil || person == "" {
		return nil
	}
	return owners.Keep(e.Kept, person, role)
}

// inviteLink adds the link of res's person to res after the reply is kept, as the link carries the invite's
// ticket. Refused for a person who joined or was removed since.
func (e *Env) inviteLink(c *rpc.Conn, res map[string]any) error {
	caller := devices.PersonOf(c)
	key, _ := res["person"].(string)
	_, id, _ := actor.Parse(key)
	if err := team.BeginLink(e.DB, id); errors.Is(err, team.ErrNoInvite) || errors.Is(err, team.ErrNoPerson) {
		return rpc.Refused(addr.Ref(key)+" has joined or was removed: an invite link is for a person who has not joined", "invite", "")
	} else if err != nil {
		return err
	}
	link, expires, err := e.makeLink(caller, key, id)
	if err != nil {
		e.linkFailed(id, err)
		return err
	}
	res["link"], res["expires_at"] = link, expires.UTC().Format("2006-01-02T15:04:05Z")
	return nil
}

func (e *Env) makeLink(caller, key string, id int64) (string, time.Time, error) {
	inviter, err := e.ownName(caller)
	if err != nil {
		return "", time.Time{}, err
	}
	if e.Invite == nil {
		return "", time.Time{}, notSignedIn()
	}
	role, err := team.Role(e.DB, id)
	if err != nil {
		return "", time.Time{}, err
	}
	_, inviterID, _ := actor.Parse(caller)
	return e.Invite(key, inviter, role, inviterID)
}

// linkFailed leaves a person whose link was being made with the reason it was not, which the list shows; a person who was invited
// before keeps the link they had.
func (e *Env) linkFailed(id int64, cause error) {
	reason := "the account server made no invite link"
	var refusal *rpc.Error
	if errors.As(cause, &refusal) {
		reason = refusal.Message
	}
	if _, err := team.StepPerson(e.DB, id, team.EventLinkFailed, team.Step{Reason: reason}); err != nil && !errors.Is(err, team.ErrNoStep) && e.Log != nil {
		e.Log("people: the failure to make a link for %s was not kept: %v", actor.Key(actor.Person, id), err)
	}
}

func notSignedIn() error {
	return rpc.Refused("sign in first: an invite link works from anywhere through the account server", "signin", "")
}

// ownName is the display name of me, the person who invites, which their invite link shows; refused while they have not named
// themself (person.rename), as the first person has not before their first invite.
func (e *Env) ownName(me string) (string, error) {
	_, id, ok := actor.Parse(me)
	if !ok || actor.KindOf(me) != actor.Person {
		return "", rpc.Refused("an invite is a person's: this caller is no person", "person", "")
	}
	name, handle, err := team.Named(e.DB, id)
	if err != nil {
		return "", err
	}
	if handle == "" {
		return "", rpc.Refused("name yourself first (person.rename): the person you invite sees who invited them", "own_name", "")
	}
	return name, nil
}

func (e *Env) rename(c *rpc.Conn, p map[string]any) (any, error) {
	me := devices.PersonOf(c)
	if me == "" {
		return nil, rpc.Refused("person.rename names the person calling, and this caller is no person", "person", "")
	}
	name, err := Name(p)
	if err != nil {
		return nil, err
	}
	_, id, _ := actor.Parse(me)
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if _, err := current(tx, id); err != nil {
			return nil, err
		}
		handle, err := team.NamePerson(tx, id, name, "")
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "handle": handle}, nil
	})
}

func (e *Env) setLook(c *rpc.Conn, p map[string]any) (any, error) {
	me := devices.PersonOf(c)
	if me == "" {
		return nil, rpc.Refused("person.set_look sets the look of the person calling, and this caller is no person", "person", "")
	}
	text, ok := p["look"].(string)
	if !ok {
		return nil, rpc.BadRequestError(team.PersonLookRule, "look", rpc.InvalidParams)
	}
	if text != "" {
		l, ok := team.ParsePersonLook(text)
		if !ok {
			return nil, rpc.BadRequestError(team.PersonLookRule, "look", rpc.InvalidParams)
		}
		text = l.Text()
	}
	_, id, _ := actor.Parse(me)
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if _, err := current(tx, id); err != nil {
			return nil, err
		}
		if err := team.SetPersonLook(tx, id, text); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	})
}

// Name is the name param: a person's display name, one line, trimmed, at most maxName characters.
func Name(p map[string]any) (string, error) {
	name, _ := p["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxName || strings.ContainsAny(name, "\r\n\t") {
		return "", rpc.BadRequestError("name is the person's name: one line of 1 to 64 characters", "name", rpc.InvalidParams)
	}
	return name, nil
}

func (e *Env) setRole(c *rpc.Conn, p map[string]any) (any, error) {
	id, err := personParam(p)
	if err != nil {
		return nil, err
	}
	role, _ := p["role"].(string)
	if !Roles[role] {
		return nil, rpc.BadRequestError("role is owner or member", "role", rpc.InvalidParams)
	}
	if err := founderStays(id); err != nil {
		return nil, err
	}
	key := actor.Key(actor.Person, id)
	e.roles.Lock() // the write and its record, one role change at a time
	defer e.roles.Unlock()
	// A demotion drops the proof before the write; a promotion keeps it inside the write, so the board lists an owner only when the proof
	// is kept too. A write that fails after its proof moved puts the proof back.
	proved := e.Kept != nil && owners.Proved(e.Kept, key)
	if role != "owner" && proved {
		if err := e.keepRole(key, role); err != nil {
			return nil, err
		}
	}
	res, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		was, err := current(tx, id)
		if err != nil {
			return nil, err
		}
		if was == "owner" && role != "owner" {
			if err := notLastOwner(tx, id); err != nil {
				return nil, err
			}
		}
		if err := team.SetRole(tx, id, role); err != nil {
			return nil, err
		}
		if role == "owner" {
			if err := e.keepRole(key, role); err != nil {
				return nil, err
			}
		}
		return map[string]any{"accepted": true}, nil
	})
	switch {
	case err != nil && role != "owner" && proved:
		err = errors.Join(err, e.keepRole(key, "owner"))
	case err != nil && role == "owner" && !proved:
		err = errors.Join(err, e.keepRole(key, "member"))
	}
	if err == nil && e.Dev != nil { // a connection holds the role it said hello with: it logs in again under the new one
		e.Dev.CloseAllOf(actor.Key(actor.Person, id))
	}
	return res, err
}

func (e *Env) remove(c *rpc.Conn, p map[string]any) (any, error) {
	id, err := personParam(p)
	if err != nil {
		return nil, err
	}
	return e.takeOut(c, id, devices.PersonOf(c))
}

// leave takes the calling person out as remove does, their turns to the first owner, who stays: the board then reads them as removed.
func (e *Env) leave(c *rpc.Conn, _ map[string]any) (any, error) {
	k, id, ok := actor.Parse(devices.PersonOf(c))
	if !ok || k != actor.Person {
		return nil, rpc.Refused("only a person's device leaves for them", "person", "")
	}
	return e.takeOut(c, id, actor.OwnerKey)
}

// takeOut removes person id, the turns they hold going to turnsTo unless that is them.
func (e *Env) takeOut(c *rpc.Conn, id int64, turnsTo string) (any, error) {
	if err := founderStays(id); err != nil {
		return nil, err
	}
	key := actor.Key(actor.Person, id)
	// The row says removed first: from then on no device of theirs logs in or pairs (person.join), so revoking the devices after leaves
	// none behind. A retry that finds the write kept revokes them again (Refresh).
	res, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		was, err := current(tx, id)
		if rpc.IsNotFound(err) {
			return nil, rpc.SettledGone("person", key)
		} else if err != nil {
			return nil, err
		}
		if e.linkHeld(id) {
			return nil, linkBusy()
		}
		if was == "owner" {
			if err := notLastOwner(tx, id); err != nil {
				return nil, err
			}
		}
		now := time.Now().Unix()
		if err := team.RemovePerson(tx, id, now); errors.Is(err, team.ErrNoStep) {
			return nil, linkBusy()
		} else if err != nil {
			return nil, err
		}
		if err := db.RecordPersonDeviceRemovals(tx, e.Kept, key, devices.PersonOf(c), now); err != nil {
			return nil, err
		}
		if turnsTo != "" && turnsTo != key {
			if err := team.TurnsTo(tx, key, turnsTo); err != nil {
				return nil, err
			}
		}
		return map[string]any{"accepted": true, "person": key}, nil
	})
	if err == nil {
		err = e.removed(key)
	}
	return res, err
}

// Left takes person id out as leave does, for a person who left at the account server on their own: their turns go to the first owner.
// The last owner stays, and is refused.
func (e *Env) Left(id int64) error {
	key := actor.Key(actor.Person, id)
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // after the commit it does nothing
	was, err := current(tx, id)
	if rpc.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if was == "owner" {
		if err := notLastOwner(tx, id); err != nil {
			return err
		}
	}
	if err := team.RemovePerson(tx, id, time.Now().Unix()); err != nil {
		return err
	}
	if err := team.TurnsTo(tx, key, actor.OwnerKey); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return e.removed(key)
}

// removed ends what a removed person still holds: their devices here, their membership at the account server, and their AI accounts.
func (e *Env) removed(key string) error {
	if actor.KindOf(key) != actor.Person {
		return nil
	}
	if err := e.keepRole(key, "member"); err != nil {
		return err
	}
	if e.Dev != nil {
		if err := e.Dev.RevokeAllOf(key); err != nil {
			return err
		}
	}
	if e.Leave != nil {
		e.Leave(key)
	}
	if e.LogOut != nil {
		e.LogOut(key)
	}
	return nil
}

// founderStays refuses a change to the founder's person (actor.OwnerKey): the daemon names them as the owner wherever it has no caller.
func founderStays(id int64) error {
	if actor.Key(actor.Person, id) == actor.OwnerKey {
		return rpc.Refused("the first owner stays an owner", "last_owner", "")
	}
	return nil
}

func personParam(p map[string]any) (int64, error) {
	key, _ := p["person"].(string)
	k, id, ok := actor.Parse(key)
	if !ok || k != actor.Person {
		return 0, rpc.BadRequestError("person is a person's key (p<n>)", "person", rpc.InvalidParams)
	}
	return id, nil
}

// current is the role of the person who has not been removed.
func current(tx *sql.Tx, id int64) (string, error) {
	role, err := team.Role(tx, id)
	if errors.Is(err, team.ErrNoPerson) {
		return "", rpc.NotFoundError("no such person: " + actor.Key(actor.Person, id))
	}
	return role, err
}

func notLastOwner(tx *sql.Tx, id int64) error {
	others, err := team.OtherOwners(tx, id)
	if err != nil {
		return err
	}
	if others == 0 {
		return rpc.Refused("the last owner stays an owner: make another person owner first", "last_owner", "")
	}
	return nil
}
