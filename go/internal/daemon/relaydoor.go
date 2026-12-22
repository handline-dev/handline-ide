package daemon

import (
	"net"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/gorilla/websocket"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// relayDoor is the master's door on the relay: the devices that cannot reach a door of it directly dial it there, end to end
// encrypted (docs/relay.md, Between devices). It serves /rpc as every door does, its connections marked rpc.RelayDoor.
// Pages use the same connection while the owner token permits them. Live screens are refused.
type relayDoor struct {
	l      *networkListener
	direct *directDoor // the direct paths found through it
	stop   chan struct{}
	kept   chan struct{} // closed once Keep has let its link go
}

// startRelay opens the relay door while this home is signed in as an owner machine; nothing when it is not, or the door is open. Only
// the acting master opens it: a machine of the cluster runs in runner mode, which never does, so a device's hello sealed to the owner
// machines' keys is answered by the master alone, and one home never both listens and dials on the relay.
func (n *netDoors) startRelay() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed || n.relay != nil {
		return
	}
	k, ok := accountsrv.Load(n.cfg.Home)
	if !ok || !k.Owner {
		return
	}
	key, err := accountsrv.StaticKey(n.cfg.Home)
	if err != nil {
		n.cfg.Log("relay: %v - the relay door stays closed", err)
		return
	}
	ln := relay.NewListener()
	l := &networkListener{ln: ln, conns: map[net.Conn]struct{}{}, pages: &relayPages{changed: n.d.relayPagesChanged}}
	up := websocket.Upgrader{CheckOrigin: n.pageOrigin}
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", n.serveRPC(l, &up, rpc.RelayDoor))
	mux.HandleFunc("/port", l.pages.serve(func(w http.ResponseWriter, r *http.Request) { n.servePort(l, &up, w, r) }))
	mux.HandleFunc("/webtab", l.pages.serve(func(w http.ResponseWriter, r *http.Request) { n.backWebTab(l, &up, w, r) }))
	direct := n.openDirect()
	mux.HandleFunc("/direct", n.serveDirect(direct))
	l.srv = &http.Server{Handler: mux, ReadHeaderTimeout: rpc.RecvTimeout}
	stop := make(chan struct{})
	tokens := &accountsrv.Tokens{C: accountsrv.New(k.Server), Key: k.Key}
	kept := make(chan struct{})
	go func() {
		defer close(kept)
		relay.Keep(k.Server, tokens.Fresh, key, ln, stop, n.cfg.Log, l.pages.connected)
	}()
	go func() { _ = l.srv.Serve(ln) }()
	n.relay = &relayDoor{l: l, direct: direct, stop: stop, kept: kept}
	n.cfg.Log("relay: this main computer is on the relay of %s", k.Server)
}

// stopRelay closes the relay door and every connection through it.
func (n *netDoors) stopRelay() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.stopRelayLocked()
}

func (n *netDoors) stopRelayLocked() {
	if n.relay == nil {
		return
	}
	r := n.relay
	n.relay = nil
	r.l.pages.stop()
	close(r.stop)
	r.direct.close()
	// Its connections close once the link is gone, so none waits on a relay that does not take a write; and not under n.mu.
	go func() {
		<-r.kept
		r.l.close()
	}()
}

// sameNetworkOnly keeps live screens off the relay and web tab RPC on the same gate as its streams.
func (d *Daemon) sameNetworkOnly(method string) bool {
	return traffic.LiveScreenMethod(method) || traffic.ScreenMethod(method) && !d.relayPagesAvailable()
}

func (d *Daemon) relayPagesAvailable() bool {
	if d.net == nil {
		return false
	}
	d.net.mu.Lock()
	defer d.net.mu.Unlock()
	return d.net.relay != nil && d.net.relay.l.pages.current() != nil
}

// wireRelay has pairing and joining carry the relay while this master is signed in.
func (d *Daemon) wireRelay() {
	if d.dev == nil {
		return
	}
	d.dev.Relay = &devices.Relay{Link: d.relayLink, Enroll: d.relayEnroll}
	before := d.dev.BeforeRevoke
	d.dev.BeforeRevoke = func(device string) {
		if before != nil {
			before(device)
		}
		d.unenroll(device)
	}
}

// relayLink is what a pairing link adds for a device elsewhere: this master's public key, a one-time ticket for the relay, and the
// account server when it is not Handline's own.
func (d *Daemon) relayLink() (url.Values, bool) {
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return nil, false
	}
	key, err := accountsrv.StaticKey(d.cfg.Home)
	if err != nil {
		d.cfg.Log("relay: %v - the pairing link carries no relay", err)
		return nil, false
	}
	tk, err := accountsrv.New(k.Server).Ticket(k.Key)
	if err != nil {
		d.cfg.Log("relay: no ticket for the pairing link: %v", err)
		return nil, false
	}
	q := url.Values{"nk": {relay.EncodeKey(key.Public)}, "tk": {tk}}
	if k.Server != accountsrv.Production {
		q.Set("as", k.Server)
	}
	return q, true
}

// accountDevice is device's id at the account server, "" when it has none.
func (d *Daemon) accountDevice(device string) string {
	id, err := dbpkg.AccountDevice(d.db, device)
	if err != nil {
		d.cfg.Log("relay: %s's id at the account server: %v", device, err)
	}
	return id
}

// relayEnroll registers dv at the account server with its public key encPub, the first time, again when renew, or when the account
// server no longer lists its registration, and answers what it keeps: the server, its id there, its key when made now, whether it is an
// owner machine, and the owner machines' public keys.
func (d *Daemon) relayEnroll(dv devices.Device, encPub string, renew bool) (map[string]any, error) {
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return nil, nil
	}
	if _, err := relay.DecodeKey(encPub); err != nil {
		return nil, rpc.BadRequestError("enc_pub is the device's public key, 32 bytes in base64url", "enc_pub", rpc.InvalidParams)
	}
	c := accountsrv.New(k.Server)
	out := map[string]any{"server": k.Server}
	before := d.accountDevice(dv.ID)
	ds, err := c.Devices(k.Key) // before the register: a list that fails loses no key made
	if err != nil {
		return nil, err
	}
	d.enrollMu.Lock()
	defer d.enrollMu.Unlock()
	acct := d.accountDevice(dv.ID)
	isOld := func(a accountsrv.Device) bool { return a.ID == acct }
	if acct == before && !slices.ContainsFunc(ds, isOld) { // an id another call made since may be missing from the list
		acct = "" // gone there: nothing to remove
	}
	if acct == "" || renew {
		id, key, owner, err := d.register(c, k.Key, dv, acct, encPub)
		if err != nil {
			return nil, err
		}
		out["device"], out["key"], out["owner"] = id, key, owner
		ds = append(slices.DeleteFunc(ds, isOld), accountsrv.Device{ID: id, Owner: owner, EncPub: encPub})
	} else {
		out["device"] = acct
	}
	out["keys"] = ownerKeys(ds)
	return out, nil
}

// register registers dv at the account server with encPub in place of old ("" for none), and keeps its id there.
func (d *Daemon) register(c *accountsrv.Client, ownerKey string, dv devices.Device, old, encPub string) (id, key string, owner bool, err error) {
	if old != "" {
		if err := c.RemoveDevice(ownerKey, old); err != nil {
			d.cfg.Log("relay: %s's old registration was not removed: %v", dv.Name, err)
		}
	}
	kind := "desktop"
	if dv.Kind == "ios" || dv.Kind == "android" {
		kind = "phone"
	}
	owner = dv.Node != "" && (dv.Role == "owner" || dv.Person == "" && dv.Role == "") // the owner's own Mac or server
	if id, key, err = c.AddDevice(ownerKey, kind, owner, encPub); err != nil {
		return "", "", false, err
	}
	if err := dbpkg.SetAccountDevice(d.db, dv.ID, id); err != nil {
		if rerr := c.RemoveDevice(ownerKey, id); rerr != nil {
			d.cfg.Log("relay: %s's registration was not taken back: %v", dv.Name, rerr)
		}
		return "", "", false, err
	}
	return id, key, owner, nil
}

// ownerKeys is the public key of every owner machine among ds, the ones a device may take as its master.
func ownerKeys(ds []accountsrv.Device) []string {
	keys := []string{}
	for _, dv := range ds {
		if dv.Owner && dv.EncPub != "" {
			keys = append(keys, dv.EncPub)
		}
	}
	return keys
}

// relayKeys is the owner machines' keys as the account server has them now, for this master to reach the next one over the relay as a
// runner before its first link asks for them (device.relay); nil when it is not signed in as an owner machine or the server does not
// answer in time.
func (d *Daemon) relayKeys() []string {
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return nil
	}
	c := accountsrv.New(k.Server)
	ds, err := c.Devices(k.Key)
	if err != nil {
		d.cfg.Log("relay: the owner machines' keys were not kept for the next main computer: %v", err)
		return nil
	}
	return ownerKeys(ds)
}

// unenroll removes a revoked device at the account server, so its key buys no relay token after the one it holds expires. It
// tries until the device is removed, the daemon stops or this master leaves the cluster.
func (d *Daemon) unenroll(device string) {
	d.unenrollRegistration(device, d.accountDevice(device))
}

func (d *Daemon) unenrollRegistration(device, acct string) {
	if acct == "" {
		return
	}
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return
	}
	d.removeRelayRegistration(k, acct, device)
}

func (d *Daemon) removeRelayRegistration(k accountsrv.Kept, acct, device string) {
	go func() {
		c := accountsrv.New(k.Server)
		for wait := time.Second; ; wait = min(2*wait, time.Minute) {
			err := c.RemoveDevice(k.Key, acct)
			if err == nil {
				return
			}
			if wait == time.Second {
				d.cfg.Log("relay: revoked device %s was not removed at the account server, which is asked again: %v", device, err)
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
