package hlclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// ErrNoRelay is a home with no place on the relay: it joined before its master signed in, or the master never did.
var ErrNoRelay = errors.New("no place on the relay: the machine joined before its main computer signed in, or the main computer never did")

// RelayWait bounds a dial over the relay: the link, the session with the master and the WebSocket's handshake.
const RelayWait = 30 * time.Second

var (
	dialersMu sync.Mutex
	dialers   = map[string]*DeviceRelay{} // by home and device at the account server: one link to the relay per home
)

// DeviceRelay dials the relay for a machine that has already paired.
type DeviceRelay struct {
	*relay.Dialer
	tokens *accountsrv.Tokens
}

func (d *DeviceRelay) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, address)
	if relay.DeviceBlocked(err) {
		// The relay uses the same notices for temporary suspension. Only the
		// account server can distinguish it from a device key that no longer exists.
		if _, refused := d.tokens.Fresh(true); refused != nil {
			err = refused
		}
	}
	var refused *accountsrv.Error
	if errors.As(err, &refused) && refused.Status == http.StatusUnauthorized && refused.Code == "unauthorized" {
		err = rpc.UnpairedError()
	}
	return conn, err
}

// RelayDialer is home's dialer to its master over the relay until LetRelayGo, trusting the owner machines' keys its join keeps.
func RelayDialer(home string) (*DeviceRelay, error) {
	k, ok := accountsrv.Load(home)
	if !ok {
		return nil, ErrNoRelay
	}
	if m, ok := joined.Of(home); !ok || len(m.Keys) == 0 {
		return nil, ErrNoRelay
	}
	dialersMu.Lock()
	defer dialersMu.Unlock()
	id := home + "\x00" + k.Server + "\x00" + k.Device
	if d := dialers[id]; d != nil {
		return d, nil
	}
	key, err := accountsrv.StaticKey(home)
	if err != nil {
		return nil, err
	}
	tokens := &accountsrv.Tokens{C: accountsrv.New(k.Server), Key: k.Key}
	wire := &relay.Dialer{Base: k.Server, Token: tokens.Get, Key: key, Keys: func() [][]byte {
		m, _ := joined.Of(home)
		return decodeKeys(m.Keys)
	}}
	d := &DeviceRelay{Dialer: wire, tokens: tokens}
	dialers[id] = d
	return d, nil
}

// LetRelayGo ends home's link to the relay, once its master's door answers again; the next dial over the relay makes a new one. The link
// closes on its own time: one still being made waits on a network that may be gone.
func LetRelayGo(home string) {
	dialersMu.Lock()
	var gone []*DeviceRelay
	for id, d := range dialers {
		if strings.HasPrefix(id, home+"\x00") {
			gone = append(gone, d)
			delete(dialers, id)
		}
	}
	dialersMu.Unlock()
	for _, d := range gone {
		go d.Close()
	}
}

func decodeKeys(in []string) [][]byte {
	var out [][]byte
	for _, s := range in {
		if b, err := relay.DecodePeerKey(s); err == nil {
			out = append(out, b)
		}
	}
	return out
}

// DialRelayDoor opens path on the master's door over the relay, as DialDoor does at its address: for a machine whose master is on
// another network. ErrNoRelay when home has no place on the relay.
func DialRelayDoor(home, path string, header http.Header) (*websocket.Conn, error) {
	d, err := RelayDialer(home)
	if err != nil {
		return nil, err
	}
	return dialOver(d, path, header)
}

func dialOver(d interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}, path string, header http.Header) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), RelayWait)
	defer cancel()
	wd := websocket.Dialer{NetDialContext: d.DialContext, HandshakeTimeout: RelayWait}
	ws, resp, err := wd.DialContext(ctx, "ws://master"+path, header)
	if err = refusedBy(resp, err); err != nil {
		return nil, fmt.Errorf("cannot reach the main computer over the relay: %w", err)
	}
	return ws, nil
}

// joinOverRelay opens the master's /rpc over the relay for a join: the ticket buys a guest token, and the session is sealed to the
// master's key the link names. close lets the relay go once the join is done. The link's account server is one this install uses
// already (accountsrv.LinkServer): home's, or one of known.
func joinOverRelay(home string, l Link, known []string) (ws *websocket.Conn, close func(), err error) {
	nk, err := relay.DecodePeerKey(l.MasterKey)
	if err != nil {
		return nil, nil, errors.New("the pairing link's key of the main computer (nk) is not a public key")
	}
	kept, _ := accountsrv.Load(home)
	server, err := accountsrv.LinkServer(l.AccountServer, slices.Concat(known, []string{kept.Server})...)
	if err != nil {
		return nil, nil, fmt.Errorf("the pairing link cannot be used: %w", err)
	}
	tok, err := accountsrv.New(server).Redeem(l.Ticket)
	if err != nil {
		return nil, nil, fmt.Errorf("the pairing link's relay ticket: %w", err)
	}
	key, err := accountsrv.StaticKey(home)
	if err != nil {
		return nil, nil, err
	}
	d := &relay.Dialer{Base: server, Token: func() (string, error) { return tok, nil }, Key: key,
		Keys: func() [][]byte { return [][]byte{nk} }}
	ws, err = dialOver(d, "/rpc", nil)
	if err != nil {
		d.Close()
		return nil, nil, err
	}
	return ws, d.Close, nil
}

// KeepRelay keeps what a master answered of this machine's place on the relay (device.redeem's or device.relay's relay): its key at
// the account server when one was made, and the owner machines' keys while token still names the join. A nil answer keeps nothing.
func KeepRelay(home, token string, r map[string]any) error {
	if r == nil {
		return nil
	}
	server, _ := r["server"].(string)
	device, _ := r["device"].(string)
	if key, _ := r["key"].(string); key != "" && server != "" && device != "" {
		if err := accountsrv.Check(server); err != nil {
			return err
		}
		owner, _ := r["owner"].(bool)
		// A sign-out still owed keeps its record: the join goes on, and the runner asks for the place again once that is done.
		err := accountsrv.Save(home, accountsrv.Kept{Server: server, Device: device, Key: key, Owner: owner})
		if err != nil && !accountsrv.Is(err, accountsrv.ErrSigningOut.Code) {
			return err
		}
	}
	raw, _ := r["keys"].([]any)
	keys := []string{}
	for _, v := range raw {
		if s, ok := v.(string); ok {
			if _, err := relay.DecodePeerKey(s); err == nil {
				keys = append(keys, s)
			}
		}
	}
	if len(keys) == 0 {
		return nil
	}
	_, err := joined.Update(home, token, func(m *joined.Master) { m.Keys = keys })
	return err
}

// EncPub is home's public key as device.redeem and device.relay take it.
func EncPub(home string) (string, error) {
	k, err := accountsrv.StaticKey(home)
	if err != nil {
		return "", err
	}
	return relay.EncodeKey(k.Public), nil
}

// RelayView is what home's place on the relay shows of the owner's machines.
type RelayView struct {
	Owners   map[string]bool // the owner machines on the relay now, by their id there
	Answered bool            // a machine on it answered as the master
}

// ProbeRelay looks at the relay from home: who is on it, and whether a master answers there within wait. An error is a relay that was
// not reached, or one home has no place on, which says nothing of the master.
func ProbeRelay(home string, wait time.Duration) (RelayView, error) {
	d, err := RelayDialer(home)
	if err != nil {
		return RelayView{}, err
	}
	owners, answered, err := d.Probe(context.Background(), wait)
	return RelayView{Owners: owners, Answered: answered}, err
}
