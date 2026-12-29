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
	"github.com/handline/handline/go/kit/joined"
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

const (
	freshRegistrations = true
	keptRegistrations  = false
)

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
	n.d.keepOwnRegistration(k)
	_ = n.d.relayKeys()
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
	q := url.Values{"nk": {relay.EncodeKey(key.MasterKey())}, "tk": {tk}}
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
// owner machine, and the keys it may take as its master (masterKeys).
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
	d.enrollMu.Lock()
	defer d.enrollMu.Unlock()
	ds, err := c.Devices(k.Key) // before the register: a list that fails loses no key made
	if err != nil {
		return nil, err
	}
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
	if keys, err := d.refreshRelayKeys(ds, freshRegistrations); err != nil { // its place is answered all the same: a key made now is not lost
		d.cfg.Log("relay: the main computers' keys were not read for %s, which keeps the ones it has: %v", dv.Name, err)
	} else {
		out["keys"] = keys
	}
	return out, nil
}

// refreshRelayKeys recomputes from the last server list and the current paired devices; it does not call the server.
func (d *Daemon) refreshRelayKeys(fresh []accountsrv.Device, ok bool) ([]string, error) {
	d.relayKeysMu.Lock()
	defer d.relayKeysMu.Unlock()
	if ok {
		d.relayRegistrations = slices.Clone(fresh)
		d.relayListKnown = true
	}
	if !d.relayListKnown || d.dev == nil {
		return nil, nil
	}
	keys, err := d.masterKeys(d.relayRegistrations)
	if err != nil {
		return nil, err
	}
	d.relayKeysCached = slices.Clone(keys)
	return keys, nil
}

func (d *Daemon) cachedRelayKeys() []string {
	d.relayKeysMu.RLock()
	defer d.relayKeysMu.RUnlock()
	return slices.Clone(d.relayKeysCached)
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

// keepOwnRegistration keeps this master's registration at the account server with its own device, as register keeps a joined machine's:
// the board's copy carries it, so the master that takes over still knows this machine as the owner's (masterKeys).
func (d *Daemon) keepOwnRegistration(k accountsrv.Kept) {
	own, ok := joined.OwnOf(d.cfg.Home)
	if !ok || k.Device == "" || d.accountDevice(own.Device) == k.Device {
		return
	}
	if err := dbpkg.SetAccountDevice(d.db, own.Device, k.Device); err != nil {
		d.cfg.Log("relay: this main computer's registration was not kept with its own device: %v", err)
	}
}

// masterKeys is the public keys a device may take as its master: this master's own, and of ds, the account server's list, those of the
// shared machines this master paired itself, whoever owns them: a machine that keeps the team's data (nodes.Holds) and whose
// registration is the one kept with its proved pairing. The account server makes an owner registration for any sign-in to the account
// and any caller with an owner key, so one this master did not pair is left out, and logged once.
func (d *Daemon) masterKeys(ds []accountsrv.Device) ([]string, error) {
	own, err := accountsrv.StaticKey(d.cfg.Home)
	if err != nil {
		return nil, err
	}
	keys := []string{relay.EncodeKey(own.MasterKey())}
	ownPublic := relay.EncodeKey(own.Public)
	paired, shared, err := d.pairedRegistrations()
	if err != nil {
		return nil, err
	}
	var strangers []accountsrv.Device
	for _, a := range ds {
		if a.EncPub == "" {
			continue
		}
		if a.Owner && !paired[a.ID] {
			strangers = append(strangers, a)
		} else if shared[a.ID] && a.EncPub != ownPublic && !slices.Contains(keys, a.EncPub) { // its own key is there with the ML-KEM fingerprint already
			keys = append(keys, a.EncPub)
		}
	}
	for _, a := range strangers {
		if a.EncPub == ownPublic || slices.Contains(keys, a.EncPub) { // an older registration of a machine it knows
			continue
		}
		if _, said := d.strangers.LoadOrStore(a.ID, true); !said {
			d.cfg.Log("relay: the account server lists owner machine %s, which this main computer did not pair: no device is told to take it as the main computer", a.ID)
		}
	}
	return keys, nil
}

// pairedRegistrations is the account server's ids of the machines this master paired, by their proved pairings, and of those of them
// that are shared.
func (d *Daemon) pairedRegistrations() (paired, shared map[string]bool, err error) {
	ds, err := d.dev.Devices()
	if err != nil {
		return nil, nil, err
	}
	paired, shared = map[string]bool{}, map[string]bool{}
	for _, dv := range ds {
		if dv.Node == "" {
			continue
		}
		_, proved, err := d.dev.PairedPerson(dv)
		if err != nil {
			return nil, nil, err
		}
		acct, err := dbpkg.AccountDevice(d.db, dv.ID)
		if err != nil {
			return nil, nil, err
		}
		if !proved || acct == "" {
			continue
		}
		paired[acct] = true
		if shared[acct], err = d.nodes.Holds(dv.Node); err != nil {
			return nil, nil, err
		}
	}
	return paired, shared, nil
}

// relayKeys is the keys a device may take as its master now (masterKeys), for this master to reach the next one over the relay as a
// runner before its first link asks for them (device.relay); nil when it is not signed in as an owner machine or the server does not
// answer in time.
func (d *Daemon) relayKeys() []string {
	d.enrollMu.Lock()
	defer d.enrollMu.Unlock()
	k, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !k.Owner {
		return nil
	}
	c := accountsrv.New(k.Server)
	ds, err := c.Devices(k.Key)
	if err == nil {
		var keys []string
		if keys, err = d.refreshRelayKeys(ds, freshRegistrations); err == nil {
			return keys
		}
	}
	d.cfg.Log("relay: the main computers' keys were not kept for the next main computer: %v", err)
	return nil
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
