package hlclient

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/protected"
)

// Invite is a person invite link read (https://handline.dev/join/<ticket>#from=&cluster=&as=): its ticket, who invites, the cluster's
// name and the account server ("" for Handline's own).
type Invite struct {
	Ticket, From, Cluster, AccountServer string
}

// ReadInvite reads a person invite link; an error for anything else, a pairing link included.
func ReadInvite(link string) (Invite, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return Invite{}, errors.New("not an invite link")
	}
	ticket, ok := strings.CutPrefix(u.Path, "/join/")
	if !ok || ticket == "" || strings.Contains(ticket, "/") {
		return Invite{}, errors.New("not an invite link: it is https://handline.dev/join/…")
	}
	q, _ := url.ParseQuery(u.Fragment)
	in := Invite{Ticket: ticket, From: q.Get("from"), Cluster: q.Get("cluster"), AccountServer: q.Get("as")}
	if in.AccountServer != "" {
		if err := accountsrv.Check(in.AccountServer); err != nil {
			return Invite{}, err
		}
	}
	return in, nil
}

// Joining is what a device that joins by an invite says: the person's name and optional look (read on their first device only), how the device is
// listed, its kind and, for a mac or a server, its node id and machine.
type Joining struct {
	Name, Look, DeviceName, Kind, Node, Machine string
}

// SignIn is how the joining device signs in with the invite: Code, the one-time code a browser sign-in gave the app; else a device code,
// which Show is given to put before the person while it is asked. Without Show, a new sign-in needs Code.
type SignIn struct {
	Code     string
	Verifier string // the PKCE verifier whose challenge started the browser sign-in that gave Code
	Show     func(accountsrv.DeviceCode)
}

// ErrMainOffline is a join that can continue with the same sign-in when the main computer returns.
var ErrMainOffline = errors.New("the main computer does not answer")

// JoinInvite signs home in at the account server with in's ticket, which makes this device the invited person's, and joins their
// cluster over the relay as them (person.join), naming them on their first device. What it answers is kept in home's protected store as
// Join keeps a join; the person's handle is answered too. A home signed in with an invite already and not joined joins with that
// sign-in (the invite is spent).
func JoinInvite(home string, in Invite, s SignIn, j Joining) (joined.Master, string, error) {
	k, err := signInOnce(home, in, s, j.Kind)
	if err != nil {
		return joined.Master{}, "", err
	}
	return joinWith(context.Background(), home, k, j, nil)
}

// SignInInvite is JoinInvite's sign-in alone, for a kind of device: the account's email, which the person's name is filled from before
// they join. A home signed in with an invite already and not joined answers that sign-in's email.
func SignInInvite(home string, in Invite, s SignIn, kind string) (string, error) {
	k, err := signInOnce(home, in, s, kind)
	return k.Email, err
}

// signInOnce is home's invited sign-in: the one kept when there is one, else a new one with in's ticket, kept. A home signed in to a
// cluster of its own, or joined already, is refused, so neither loses what it has.
func signInOnce(home string, in Invite, s SignIn, kind string) (accountsrv.Kept, error) {
	if protected.InAgentSession() { // before the invite is spent: its key could not be kept
		return accountsrv.Kept{}, protected.ErrNotTheFounder
	}
	if k, ok := accountsrv.Load(home); ok {
		if k.Owner {
			return accountsrv.Kept{}, errors.New("signed in to a cluster of its own already: open the invite in the Handline app, which joins it beside that one")
		}
		if _, ok := joined.Of(home); ok {
			return accountsrv.Kept{}, errors.New("joined a cluster already")
		}
		return k, nil
	}
	if s.Code == "" && s.Show == nil {
		return accountsrv.Kept{}, errors.New("Sign in first") //nolint:staticcheck // the Mac app matches this exact text
	}
	server := in.AccountServer
	if server == "" {
		server = accountsrv.Production
	}
	key, err := accountsrv.StaticKey(home)
	if err != nil {
		return accountsrv.Kept{}, err
	}
	g, err := signInInvited(accountsrv.New(server), in.Ticket, kindAt(kind), relay.EncodeKey(key.Public), s)
	if err != nil {
		return accountsrv.Kept{}, err
	}
	if g.Device.Person == "" {
		return accountsrv.Kept{}, errors.New("the account server joined this device to no invited person")
	}
	k := accountsrv.Kept{Server: server, Cluster: g.Cluster, Device: g.Device.ID, Key: g.Device.Key, Email: g.Account.Email}
	if err := accountsrv.Save(home, k); err != nil {
		return accountsrv.Kept{}, err
	}
	return k, nil
}

// joinWith joins the cluster of k, an invited person's sign-in, through the relay to its owner machines.
func joinWith(ctx context.Context, home string, k accountsrv.Kept, j Joining, show func(AppApproval) error) (joined.Master, string, error) {
	server := k.Server
	ds, err := accountsrv.New(server).Devices(k.Key)
	if err != nil {
		return joined.Master{}, "", fmt.Errorf("signed in, but the cluster's owner machines were not read: %w", err)
	}
	var keys []string
	for _, dv := range ds {
		if dv.Owner && dv.EncPub != "" {
			keys = append(keys, dv.EncPub)
		}
	}
	if len(keys) == 0 {
		return joined.Master{}, "", fmt.Errorf("the cluster has no owner machine on the relay: %w", ErrMainOffline)
	}
	return joinAsInvited(ctx, home, k, keys, j, show)
}

// LeaveMembership ends, from this device, the membership home's invite sign-in holds at its account server, with the person's devices and
// open invites there: asked again with a growing wait until the server takes it, refuses it, or within passes. A home with no invite
// sign-in has none to end: false.
func LeaveMembership(home string, within time.Duration) (bool, error) {
	k, ok := accountsrv.Load(home)
	if !ok || k.Owner {
		return false, nil
	}
	c := accountsrv.New(k.Server)
	until := time.Now().Add(within)
	for wait := time.Second; ; wait = min(2*wait, 15*time.Second) {
		err := c.Leave(k.Key)
		if err == nil || accountsrv.Refused(err) || time.Now().Add(wait).After(until) {
			return true, err
		}
		time.Sleep(wait)
	}
}

// kindAt is the account server's kind for a device kind: a phone, else a desktop.
func kindAt(kind string) string {
	if kind == "ios" || kind == "android" {
		return "phone"
	}
	return "desktop"
}

// signInInvited is the account server's grant for a sign-in with the invite ticket: at once with s.Code, else by a device code shown
// with s.Show and asked every interval until the person approves, refuses or it expires.
func signInInvited(c *accountsrv.Client, ticket, kind, pub string, s SignIn) (accountsrv.Grant, error) {
	if s.Code != "" {
		return c.FinishSignIn(s.Code, s.Verifier, kind, pub, ticket)
	}
	dc, err := c.StartSignIn(kind)
	if err != nil {
		return accountsrv.Grant{}, err
	}
	s.Show(dc)
	every := time.Duration(max(dc.Interval, 1)) * time.Second
	until := time.Now().Add(time.Duration(max(dc.ExpiresIn, 60)) * time.Second)
	for time.Now().Before(until) {
		time.Sleep(every)
		g, err := c.PollSignIn(dc.DeviceCode, kind, pub, ticket)
		switch {
		case accountsrv.Is(err, "authorization_pending"):
		case accountsrv.Is(err, "slow_down"):
			every += 5 * time.Second
		case err == nil || accountsrv.Refused(err):
			return g, err
		}
	}
	return accountsrv.Grant{}, errors.New("the sign-in expired: open the invite link again")
}

// joinAsInvited calls person.join at the master over the relay, sealed to the owner machines' keys, and keeps the token it answers.
func joinAsInvited(ctx context.Context, home string, k accountsrv.Kept, keys []string, j Joining, show func(AppApproval) error) (joined.Master, string, error) {
	key, err := accountsrv.StaticKey(home)
	if err != nil {
		return joined.Master{}, "", err
	}
	tokens := &accountsrv.Tokens{C: accountsrv.New(k.Server), Key: k.Key}
	d := &relay.Dialer{Base: k.Server, Token: tokens.Get, Key: key, Keys: func() [][]byte { return decodeKeys(keys) }}
	defer d.Close()
	stop := context.AfterFunc(ctx, d.Close)
	defer stop()
	ws, err := dialOver(d, "/rpc", nil)
	if err != nil {
		return joined.Master{}, "", errors.Join(ErrMainOffline, err)
	}
	defer ws.Close()
	params := map[string]any{"name": j.Name, "email": k.Email, "device_name": j.DeviceName, "kind": j.Kind, "node": j.Node,
		"machine": j.Machine, "request_id": "join-" + k.Device + "-" + fmt.Sprint(time.Now().UnixNano())}
	if j.Look != "" {
		params["look"] = j.Look
	}
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "person.join", "params": params}
	_ = ws.SetWriteDeadline(time.Now().Add(RelayWait))
	if err := ws.WriteJSON(req); err != nil {
		return joined.Master{}, "", errors.Join(ErrMainOffline, err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(RelayWait))
	var reply struct {
		Result struct {
			Handle string `json:"handle"`
			Token  string `json:"token"`
			Device string `json:"device"`
			Node   string `json:"node"`
		} `json:"result"`
		Error *struct {
			Message string         `json:"message"`
			Data    map[string]any `json:"data"`
		} `json:"error"`
	}
	lost := func(err error) (joined.Master, string, error) {
		return joined.Master{}, "", fmt.Errorf("%w: join again", err)
	}
	if err := ws.ReadJSON(&reply); err != nil {
		return lost(errors.Join(ErrMainOffline, err))
	}
	if reply.Error != nil {
		reason, _ := reply.Error.Data["reason"].(string)
		if reason == "" {
			reason = reply.Error.Message
		}
		if reply.Error.Data["gate"] == "signin" {
			return joined.Master{}, "", fmt.Errorf("%s: %w", reason, ErrJoinAccountServer)
		}
		if reply.Error.Data["gate"] == "invite" {
			return joined.Master{}, "", fmt.Errorf("%s: %w", reason, ErrNoAppTeam)
		}
		if reply.Error.Data["gate"] == "approval" {
			if show == nil {
				return joined.Master{}, "", ErrApprovalRequired
			}
			err := keepApprovalFromRelay(ws, key, home, k, j, memberApproval, show)
			master, _ := joined.Of(home)
			return master, "", err
		}
		return joined.Master{}, "", errors.New(reason)
	}
	r := reply.Result
	if r.Token == "" || r.Device == "" {
		return lost(errors.New("the main computer answered no token"))
	}
	if r.Node != "" && r.Node != j.Node {
		if err := joined.KeepNodeID(home, r.Node); err != nil {
			return lost(err)
		}
	}
	if _, ok := joined.BoardOf(home); !ok {
		if err := joined.KeepBoard(home, joined.OwnBoard); err != nil {
			return lost(err)
		}
	}
	m := joined.Master{Token: r.Token, Device: r.Device, Keys: keys, At: time.Now().Unix()}
	if err := joined.Keep(home, m); err != nil {
		return lost(err)
	}
	return m, r.Handle, nil
}
