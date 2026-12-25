package phone

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

// readInvite is a person invite link and the id of the cluster it joins: the ticket's, so a sign-in kept for the link is found again
// after the app ends.
func readInvite(link string) (hlclient.Invite, string, error) {
	in, err := hlclient.ReadInvite(link)
	if err != nil {
		return in, "", err
	}
	sum := sha256.Sum256([]byte(in.Ticket))
	return in, hex.EncodeToString(sum[:8]), nil
}

// InviteSignIn signs this phone in at the invite link's account server with code, the one-time code a browser sign-in gave (SignInPage),
// and verifier, that page's PKCE verifier, which spends the invite and makes this phone the invited person's: the account's email, which their name is filled from. With no
// code it is the email of a sign-in kept for the link, "" for none.
func (c *Client) InviteSignIn(link, code, verifier string) (string, error) {
	in, id, err := readInvite(link)
	if err != nil {
		return "", err
	}
	if code == "" {
		k, _ := accountsrv.Load(id)
		return k.Email, nil
	}
	return hlclient.SignInInvite(id, in, hlclient.SignIn{Code: code, Verifier: verifier}, "ios", c.signedInAt()...)
}

// InviteJoin joins the cluster of the invite link this phone signed in with, as the invited person named name, its device named device,
// and picks it: its id. A cluster this phone joined with the link already is picked again. It is listed only once joined, so a join the
// app's end cuts short keeps its sign-in, which the invite spent: the next try joins again with it, or lists what the master answered.
func (c *Client) InviteJoin(link, name, device string) (string, error) {
	in, id, err := readInvite(link)
	if err != nil {
		return "", err
	}
	c.inviteMu.Lock() // two joins of one sign-in would both pair a device
	defer c.inviteMu.Unlock()
	list, err := c.joined()
	if err != nil {
		return "", err
	}
	if at(list, id) >= 0 {
		return id, c.Pick(id)
	}
	if _, ok := accountsrv.Load(id); !ok {
		return "", errors.New("not signed in with this invite: sign in first")
	}
	m, ok := joined.Of(id)
	if !ok {
		if m, _, err = hlclient.JoinInvite(id, in, hlclient.SignIn{}, hlclient.Joining{Name: name, DeviceName: device, Kind: "ios"}); err != nil {
			return "", err
		}
	}
	if err := c.listJoined(id, m, byInvite); err != nil {
		return "", err
	}
	return id, nil
}

// InviteDecline drops the sign-in this phone kept for the invite link; a cluster it joined with the link stays.
func (c *Client) InviteDecline(link string) error {
	_, id, err := readInvite(link)
	if err != nil {
		return err
	}
	c.inviteMu.Lock()
	defer c.inviteMu.Unlock()
	list, err := c.list()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(k cluster) bool { return k.ID == id }) {
		return nil
	}
	if _, ok := joined.Of(id); ok {
		return nil
	}
	return c.forget(id)
}
