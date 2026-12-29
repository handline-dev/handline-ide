package hlclient

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/netgate"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/protected"
)

// Join redeems a pairing link's code at the master it names, as this machine: name, kind (mac or server), node id and machine
// (sysres.MachineID). The master's door is tried first, pinned to the link's fingerprint; when it cannot be reached and the link carries
// the relay, the master is reached there, sealed to its key. What it answers is kept in home's protected store; a machine the master
// knows already keeps the node it had there, which becomes home's node id. known are the account servers this install is signed in at
// from its other homes: the relay is taken at the link's only when it is one of them, home's own or Handline's (accountsrv.LinkServer).
func Join(home, link, name, kind, node, machine string, known ...string) (joined.Master, error) {
	if protected.InAgentSession() { // checked before the code is spent: its token could not be kept
		return joined.Master{}, protected.ErrNotTheFounder
	}
	l, err := ReadLink(link)
	if err != nil {
		return joined.Master{}, err
	}
	addrs, code, fp := l.Doors(), l.Code, l.FP
	var ws *websocket.Conn
	viaRelay := false
	if l.Direct {
		var found string
		ws, found, err = DialMasterFound(addrs, fp, l.Signer)
		if found != "" {
			addrs = append(slices.Clone(addrs), found) // heard on the LAN: kept with the doors the link named
		}
	}
	if ws == nil && l.Ticket != "" {
		var done func()
		var rerr error
		if ws, done, rerr = joinOverRelay(home, l, known); rerr != nil {
			if err == nil {
				return joined.Master{}, rerr
			}
			return joined.Master{}, fmt.Errorf("%w; over the relay: %w", err, rerr)
		}
		viaRelay = true
		defer done()
	} else if err != nil {
		return joined.Master{}, NotReachableOn(err)
	}
	defer ws.Close()
	pub, err := EncPub(home)
	if err != nil {
		return joined.Master{}, err
	}
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "device.redeem", "params": map[string]any{
		"code": code, "name": name, "kind": kind, "node": node, "machine": machine, "enc_pub": pub,
		"request_id": "join-" + node + "-" + fmt.Sprint(time.Now().UnixNano())}}
	ws.SetWriteDeadline(time.Now().Add(Quick))
	if err := ws.WriteJSON(req); err != nil {
		return joined.Master{}, err
	}
	ws.SetReadDeadline(time.Now().Add(Quick))
	var reply struct {
		Result struct {
			Token      string         `json:"token"`
			Device     string         `json:"device"`
			Node       string         `json:"node"`
			Relay      map[string]any `json:"relay"`
			LoginOwner string         `json:"login_owner"`
		} `json:"result"`
		Error *struct {
			Message string         `json:"message"`
			Data    map[string]any `json:"data"`
		} `json:"error"`
	}
	// From here the master may have made the device: a token not kept is lost, and the machine joins again for another.
	lost := func(err error) (joined.Master, error) {
		return joined.Master{}, fmt.Errorf("%w: join again", err)
	}
	if err := ws.ReadJSON(&reply); err != nil {
		return lost(err)
	}
	if reply.Error != nil {
		reason, _ := reply.Error.Data["reason"].(string)
		if reason == "" {
			reason = reply.Error.Message
		}
		return joined.Master{}, errors.New(reason)
	}
	if reply.Result.Token == "" || reply.Result.Device == "" {
		return lost(errors.New("the main computer answered no token"))
	}
	if n := reply.Result.Node; n != "" && n != node {
		if err := joined.KeepNodeID(home, n); err != nil {
			return lost(err)
		}
	}
	if _, ok := joined.BoardOf(home); !ok { // a home that joins again keeps the record of the board it set aside first
		if err := joined.KeepBoard(home, joined.OwnBoard); err != nil {
			return lost(err)
		}
	}
	m := joined.Master{Addrs: addrs, Fingerprint: fp, Signer: l.Signer, Token: reply.Result.Token, Device: reply.Result.Device, At: time.Now().Unix()}
	if viaRelay {
		m.Keys = []string{l.MasterKey}
	}
	if err := joined.Keep(home, m); err != nil {
		return lost(err)
	}
	if err := KeepRelay(home, m.Token, reply.Result.Relay); err != nil {
		return lost(err)
	}
	if err := accountsrv.KeepLoginOwner(home, reply.Result.LoginOwner); err != nil {
		return lost(err)
	}
	// A machine that reached its master over the relay has no other way back to it: without its own place there it is not joined. A key
	// its home keeps may be another master's.
	if key, _ := reply.Result.Relay["key"].(string); viaRelay && key == "" {
		return lost(fmt.Errorf("the main computer joined %s but gave it no place on the relay (the account server did not answer it)", name))
	}
	m, _ = joined.Of(home)
	return m, nil
}

// Link is a pairing link read: the master's door and code, the certificate fingerprint to pin, whether the door can be trusted
// directly, and the relay it carries when its master is signed in: the master's public key, a one-time ticket and the account server
// ("" for Handline's own).
type Link struct {
	Addr, Code, FP string
	// More are the other doors the link names (a= in it), each a candidate beside Addr: the master's other addresses on this network.
	More                             []string
	Signer                           string // the fingerprint of the ML-DSA-65 key the master's door signs its connections with ("" for none)
	Direct                           bool
	MasterKey, Ticket, AccountServer string
}

// ReadLink reads a pairing link as ParseLink does; a door it cannot trust is still a link when the relay is on it, which is then the
// only way to the master: the master's key, not the address, is what the join trusts there.
func ReadLink(link string) (Link, error) {
	addr, code, fp, err := ParseLink(link)
	var l Link
	if u, perr := url.Parse(strings.TrimSpace(link)); perr == nil {
		q := u.Query()
		if u.Scheme == "http" || u.Scheme == "https" {
			q, _ = url.ParseQuery(u.Fragment)
		}
		l.MasterKey, l.Ticket, l.AccountServer = q.Get("nk"), q.Get("tk"), q.Get("as")
		if sg := strings.ToLower(q.Get("sg")); sg != "" {
			if b, err := hex.DecodeString(sg); err != nil || len(b) != sha256.Size {
				return Link{}, errors.New("the pairing link's sg is not a sha256 fingerprint")
			}
			l.Signer = sg
		}
		l.More = q["a"]
		if code == "" {
			code = q.Get("pair")
			if u.Scheme == "handline" {
				code = q.Get("code")
			}
		}
	}
	if err != nil && (l.MasterKey == "" || l.Ticket == "" || code == "") {
		return Link{}, err
	}
	l.Addr, l.Code, l.FP, l.Direct = addr, code, fp, err == nil
	l.More = slices.DeleteFunc(l.More, func(a string) bool { return a == "" || a == addr || !TrustedAddr(a, fp) })
	return l, nil
}

// Doors are the addresses to dial: the link's own, then the others it names.
func (l Link) Doors() []string {
	if l.Addr == "" {
		return nil
	}
	return slices.Concat([]string{l.Addr}, l.More)
}

// NotReachableOn is err, a direct dial's, said in the words a person reads when no way is left: the relay is what reaches the master
// from another network, and it needs the sign-in. An err with a door that answered (a certificate or key that does not match, a
// refusal) stays in its own words: signing in does not fix it.
func NotReachableOn(err error) error {
	if err == nil || !unanswered(err) {
		return err
	}
	return fmt.Errorf("%s (%w)", NotReachable, err)
}

// unanswered is whether no door of err's dial answered: every error in it is the network's.
func unanswered(err error) bool {
	if each, ok := err.(interface{ Unwrap() []error }); ok {
		return !slices.ContainsFunc(each.Unwrap(), func(e error) bool { return !unanswered(e) })
	}
	if alert := (*net.OpError)(nil); errors.As(err, &alert) && alert.Op == "remote error" {
		return false // the door answered with a TLS alert
	}
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// NotReachable is what a machine says when no door of its master answers and it has no relay to try.
const NotReachable = "Not reachable on this network. Sign in to Handline to connect from anywhere."

// ParseLink reads a pairing link: the browser link device.pair gives (http(s)://host:port/#pair=code, with &fp= on a self-made
// certificate) or a handline://pair?host=&code=&fp= one. It is trusted as the apps trust one: with a certificate fingerprint to pin, or
// for a Tailscale name (*.ts.net), which resolves only on the tailnet, or for loopback.
func ParseLink(link string) (addr, code, fp string, err error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return "", "", "", errors.New("not a pairing link")
	}
	switch {
	case u.Scheme == "handline" && u.Host == "pair":
		q := u.Query()
		addr, code, fp = q.Get("host"), q.Get("code"), q.Get("fp")
	case u.Scheme == "http" || u.Scheme == "https":
		q, _ := url.ParseQuery(u.Fragment)
		addr, code, fp = u.Host, q.Get("pair"), q.Get("fp")
	default:
		return "", "", "", errors.New("not a pairing link: it is the link Connect a device gives, https://… or http://…")
	}
	fp = strings.ToLower(fp)
	if addr == "" || code == "" {
		return "", "", "", errors.New("the pairing link names no host or no code")
	}
	if b, err := hex.DecodeString(fp); err != nil || fp != "" && len(b) != sha256.Size {
		return "", "", "", errors.New("the pairing link's fp is not a sha256 fingerprint")
	}
	host := strings.ToLower(strings.TrimSuffix(hostOnly(addr), "."))
	if ip := net.ParseIP(host); fp == "" && !strings.HasSuffix(host, ".ts.net") && (ip == nil || !ip.IsLoopback()) && host != "localhost" {
		return "", "", "", fmt.Errorf("this pairing link has no certificate fingerprint, and %s is not a Tailscale name (*.ts.net), so it cannot be trusted", addr)
	}
	return addr, code, fp, nil
}

func hostOnly(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

// DialMaster opens the master's /rpc at addr over a websocket, pinned to the certificate fingerprint fp ("" for a plain door) and the
// identity key signer names (see DialDoorSigned).
func DialMaster(addr, fp, signer string) (*websocket.Conn, error) {
	return DialDoor(addr, fp, signer, "/rpc", nil)
}

// DialDoor opens path (with its query) on the master's door at addr over a websocket with header, pinned as DialMaster is.
func DialDoor(addr, fp, signer, path string, header http.Header) (*websocket.Conn, error) {
	return DialDoorSigned(DoorWait, addr, fp, signer, path, header)
}

// DialDoorSigned is DialDoor with wait as its bound, from the TCP connection to the websocket's answer, and, with signer, the fingerprint of the ML-DSA-65 key the pairing named, also has the door prove it
// holds that key on this connection (internal/doorsig) before anything else is sent over it, the header with a token included: a
// certificate alone is ECDSA, which a quantum computer could forge while the connection is made. An empty signer (a pairing from before
// the key) is refused, naming the step to take: a door pinned by its certificate alone is a pairing a quantum computer could break.
func DialDoorSigned(wait time.Duration, addr, fp, signer, path string, header http.Header) (*websocket.Conn, error) {
	return dialDoor(context.Background(), wait, addr, fp, signer, path, header)
}

func dialDoor(ctx context.Context, wait time.Duration, addr, fp, signer, path string, header http.Header) (*websocket.Conn, error) {
	dialer := websocket.Dialer{HandshakeTimeout: wait, NetDialContext: netgate.Dial(false)}
	scheme := "ws"
	if signer != "" && fp == "" {
		return nil, fmt.Errorf("cannot reach the main computer at %s: the pairing names an identity key for a door with no certificate", addr)
	}
	if fp != "" && signer == "" {
		return nil, fmt.Errorf("cannot reach the main computer at %s: this pairing names its certificate alone, which a future quantum computer could forge: pair again", addr)
	}
	if fp != "" {
		scheme = "wss"
		conf := &tls.Config{
			InsecureSkipVerify: true, // the master's certificate is its own: the fingerprint the link names is what is trusted
			VerifyConnection: func(cs tls.ConnectionState) error {
				if len(cs.PeerCertificates) == 0 {
					return errors.New("the main computer showed no certificate")
				}
				sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
				if hex.EncodeToString(sum[:]) != fp {
					return errors.New("the main computer's certificate is not the one the pairing link names")
				}
				return nil
			},
		}
		dialer.TLSClientConfig = conf
		if signer != "" {
			dialer.NetDialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				return dialProven(ctx, dialer.NetDialContext, conf, network, address, signer)
			}
		}
	}
	ws, resp, err := dialer.DialContext(ctx, scheme+"://"+addr+path, header)
	if err = refusedBy(resp, err); err != nil {
		return nil, fmt.Errorf("cannot reach the main computer at %s: %w", addr, err)
	}
	return ws, nil
}

// refusedBy is err, a websocket dial's, as a DoorRefused when the door answered it with a refusal; it closes resp's body.
func refusedBy(resp *http.Response, err error) error {
	if resp == nil || resp.Body == nil {
		return err
	}
	defer resp.Body.Close()
	if err != nil && resp.StatusCode != http.StatusSwitchingProtocols {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &DoorRefused{Status: resp.StatusCode, Said: strings.TrimSpace(string(b))}
	}
	return err
}

// DoorRefused is the master's door answering a dial with a refusal: its HTTP status and the line it said.
type DoorRefused struct {
	Status int
	Said   string
}

func (e *DoorRefused) Error() string { return e.Said }
