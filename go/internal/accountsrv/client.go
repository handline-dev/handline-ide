// Package accountsrv is the daemon's side of the account server (docs/account-server.md): sign-in, the cluster's devices, join tickets
// and relay tokens, and this home's grant and static key, kept in a protected folder no agent session can read.
package accountsrv

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/netgate"
)

// Production is the account server a build talks to unless the account_server setting names another.
const Production = "https://api.handline.dev"

// Error is the account server's refusal: its HTTP status and error code (authorization_pending, invalid_grant, forbidden, ...).
type Error struct {
	Status int
	Code   string
}

func (e *Error) Error() string { return fmt.Sprintf("account server: %s (%d)", e.Code, e.Status) }

// Is says whether err is the account server's refusal with code.
func Is(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// Refused says whether err is the account server's own refusal, which asking again does not change: not a server fault or an answer
// that never came.
func Refused(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status < http.StatusInternalServerError
}

// Client calls one account server.
type Client struct {
	Base string // https://host
	HTTP *http.Client
	// heard, on a Stored client, takes what the server answered of a key; it answers why that could not be kept.
	heard func(key string, answer error) error
}

// New is a client of the account server at base. Its wait is short: a master that moves waits for a machine's registration, three calls.
func New(base string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), HTTP: &http.Client{Timeout: 5 * time.Second, Transport: netgate.Transport()}}
}

// Check says whether base can be an account server's address: https, or http on loopback for a test.
func Check(base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.Path != "" && u.Path != "/" || u.RawQuery != "" {
		return fmt.Errorf("not an account server address: %q", base)
	}
	if u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1") {
		return nil
	}
	return fmt.Errorf("an account server is reached over https: %q", base)
}

// Own is the account server this install signs in at: $HANDLINE_ACCOUNT_SERVER (a staging server), else Handline's.
func Own() string { return cmp.Or(os.Getenv("HANDLINE_ACCOUNT_SERVER"), Production) }

// LinkServer is the account server this install uses for a link whose as= is as: Handline's for none. A link never brings one in, so
// as must be Handline's, Own or one of known (where this install is signed in), and the answer is this install's own spelling of it;
// http on loopback, a test's, is taken as the link has it.
func LinkServer(as string, known ...string) (string, error) {
	if as == "" {
		return Production, nil
	}
	if err := Check(as); err != nil {
		return "", err
	}
	o := origin(as)
	if strings.HasPrefix(o, "http://") { // loopback, by Check
		return o, nil
	}
	for _, k := range slices.Concat([]string{Production, Own()}, known) {
		if origin(k) == o {
			return k, nil
		}
	}
	return "", fmt.Errorf("a link may not name an account server this device does not use: %q", as)
}

// origin is base's scheme and host, as two addresses compare; "" for no address.
func origin(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func (c *Client) call(method, path, key string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.Base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the account server: %w", err)
	}
	defer resp.Body.Close()
	answer := answerOf(resp, out)
	if key != "" && c.heard != nil {
		return errors.Join(answer, c.heard(key, answer))
	}
	return answer
}

// answerOf is the server's answer: its refusal, or its body read into out.
func answerOf(resp *http.Response, out any) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) != nil || e.Error == "" { // a body that is not the server's JSON
			e.Error = http.StatusText(resp.StatusCode)
		}
		return &Error{Status: resp.StatusCode, Code: e.Error}
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("account server: an answer that is not JSON: %w", err)
	}
	return nil
}

// DeviceCode is a sign-in started on a machine without a browser: the person opens VerifyURL on any screen and approves UserCode.
type DeviceCode struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	VerifyURI  string `json:"verification_uri"`
	VerifyURL  string `json:"verification_uri_complete"`
	ExpiresIn  int64  `json:"expires_in"`
	Interval   int64  `json:"interval"`
}

// StartSignIn starts a device code sign-in for a device of kind (desktop or phone).
func (c *Client) StartSignIn(kind string) (DeviceCode, error) {
	var d DeviceCode
	err := c.call("POST", "/v1/signin/device", "", map[string]any{"kind": kind}, &d)
	return d, err
}

// Grant is a finished sign-in: the account, its cluster and this device with its key, which is shown once.
type Grant struct {
	Account struct {
		ID       string `json:"id"`
		Email    string `json:"email"`
		Provider string `json:"provider"` // google or github: the one this sign-in went through; "" from a server that does not say
	} `json:"account"`
	Cluster string `json:"cluster"`
	Device  struct {
		ID     string `json:"id"`
		Key    string `json:"key"`
		Owner  bool   `json:"owner"`
		Person string `json:"person"` // the person key of a sign-in with a person invite; "" for the account's own cluster
	} `json:"device"`
}

// PollSignIn asks once whether the device code was approved: an *Error with authorization_pending or slow_down until it is. invite is
// a person invite's ticket, which joins the invited cluster as that person; "" for the account's own cluster.
func (c *Client) PollSignIn(deviceCode, kind, encPub, invite string) (Grant, error) {
	return c.token(map[string]any{"device_code": deviceCode, "device": map[string]any{"kind": kind, "enc_pub": encPub}}, invite)
}

// FinishSignIn redeems the one-time code a browser sign-in gave the app's loopback listener, with the PKCE verifier whose challenge
// started that sign-in; invite as PollSignIn's.
func (c *Client) FinishSignIn(code, verifier, kind, encPub, invite string) (Grant, error) {
	return c.token(map[string]any{"code": code, "code_verifier": verifier, "device": map[string]any{"kind": kind, "enc_pub": encPub}}, invite)
}

// PKCE is a new verifier for a loopback sign-in and its S256 challenge (RFC 7636): the challenge goes in the sign-in's start, the
// verifier stays here until FinishSignIn.
func PKCE() (verifier, challenge string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func (c *Client) token(body map[string]any, invite string) (Grant, error) {
	if invite != "" {
		body["invite"] = invite
	}
	var g Grant
	if err := c.call("POST", "/v1/signin/token", "", body, &g); err != nil {
		return Grant{}, err
	}
	if g.Device.ID == "" || g.Device.Key == "" {
		return Grant{}, errors.New("account server: a grant with no device key")
	}
	return g, nil
}

// Device is a device of the cluster as the account server lists it.
type Device struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Owner  bool   `json:"owner"`
	Person string `json:"person"` // the invited person it is bound to; "" for the owner's devices
	EncPub string `json:"enc_pub"`
	// Email and Provider are the account that signed the device in, as an owner machine reads them; "" from a server that does not say.
	Email    string `json:"email"`
	Provider string `json:"provider"`
}

// Devices lists the cluster's devices.
func (c *Client) Devices(key string) ([]Device, error) {
	var out struct {
		Devices []Device `json:"devices"`
	}
	if err := c.call("GET", "/v1/devices", key, nil, &out); err != nil {
		return nil, err
	}
	if out.Devices == nil { // not an empty cluster: the caller's own device is always listed
		return nil, errors.New("account server: an answer with no devices")
	}
	return out.Devices, nil
}

// Member is a person who accepted an invite, whether or not they registered a device.
type Member struct {
	Person string `json:"person"`
	Account
	Name string `json:"name,omitempty"`
}

// Members lists the cluster's accepted memberships, from an owner machine.
func (c *Client) Members(key string) ([]Member, error) {
	var out struct {
		Members []Member `json:"members"`
	}
	err := c.call("GET", "/v1/members", key, nil, &out)
	return out.Members, err
}

// AddDevice registers a device of the cluster, from an owner machine; its key is shown once.
func (c *Client) AddDevice(key, kind string, owner bool, encPub string) (id, devKey string, err error) {
	var out struct {
		ID  string `json:"id"`
		Key string `json:"key"`
	}
	if err := c.call("POST", "/v1/devices", key, map[string]any{"kind": kind, "owner": owner, "enc_pub": encPub}, &out); err != nil {
		return "", "", err
	}
	if out.ID == "" || out.Key == "" {
		return "", "", errors.New("account server: a device with no key")
	}
	return out.ID, out.Key, nil
}

// RemoveDevice removes a device of the cluster; one already gone is no error.
func (c *Client) RemoveDevice(key, id string) error {
	err := c.call("DELETE", "/v1/devices/"+url.PathEscape(id), key, nil, nil)
	if Is(err, "not_found") {
		return nil
	}
	return err
}

// Push is one notice for a phone as the account server passes it to Apple: what is in the clear, and the rest sealed for the phone.
type Push struct {
	Token    string `json:"token"`
	Sandbox  bool   `json:"sandbox"`
	Badge    *int   `json:"badge,omitempty"` // the icon's number; nil leaves it as it is
	Silent   bool   `json:"silent"`
	Sealed   string `json:"sealed,omitempty"`
	Collapse string `json:"collapse,omitempty"`
}

// Push sends p to a phone, from an owner machine: an *Error with code gone when Apple says the address is dead.
func (c *Client) Push(key string, p Push) error { return c.call("POST", "/v1/push", key, p, nil) }

// Ticket is a one-time ticket a joining machine redeems for a guest relay token, for 15 minutes.
func (c *Client) Ticket(key string) (string, error) {
	var out struct {
		Ticket string `json:"ticket"`
	}
	err := c.call("POST", "/v1/tickets", key, nil, &out)
	return out.Ticket, err
}

// Redeem spends a ticket for a guest relay token.
func (c *Client) Redeem(ticket string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.call("POST", "/v1/tickets/redeem", "", map[string]any{"ticket": ticket}, &out)
	return out.Token, err
}

// RelayToken is a relay token for the device whose key this is, good for 24 hours, and when it expires (unix seconds).
func (c *Client) RelayToken(key string) (string, int64, error) {
	var out struct {
		Token     string `json:"token"`
		ExpiresAt int64  `json:"expires_at"`
	}
	err := c.call("POST", "/v1/relay-token", key, nil, &out)
	return out.Token, out.ExpiresAt, err
}

// Invite is a person invite for person, the cluster's own key for them (p<n>): its ticket, which a sign-in spends to join as that
// person, and when it expires (unix seconds).
func (c *Client) Invite(key, person string) (ticket string, expiresAt int64, err error) {
	var out struct {
		Ticket    string `json:"ticket"`
		ExpiresAt int64  `json:"expires_at"`
	}
	if err := c.call("POST", "/v1/invites", key, map[string]any{"person": person}, &out); err != nil {
		return "", 0, err
	}
	if out.Ticket == "" {
		return "", 0, errors.New("account server: an invite with no ticket")
	}
	return out.Ticket, out.ExpiresAt, nil
}

// Leave ends the membership of the person whose device key is, from that device: their devices, this one too, and open invites there
// end with it. A key the server no longer knows, as after a leave it took, is no error.
func (c *Client) Leave(key string) error {
	err := c.call("DELETE", "/v1/membership", key, nil, nil)
	if Is(err, "unauthorized") {
		return nil
	}
	return err
}

// RemoveMember removes person from the cluster, and with them their devices and open invites there; one with none is no error.
func (c *Client) RemoveMember(key, person string) error {
	err := c.call("DELETE", "/v1/members/"+url.PathEscape(person), key, nil, nil)
	if Is(err, "not_found") {
		return nil
	}
	return err
}
