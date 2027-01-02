package daemon

import (
	"cmp"
	"context"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/doorsig"
	"github.com/handline/handline/go/internal/netgate"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// networkListener is one network door: the same JSON-RPC over a WebSocket on one IP, TLS or plain (a Tailscale address), closed to
// every caller a device token has not opened (see rpc.NetGate), and /port to the agents' servers (port.go).
type networkListener struct {
	ln    net.Listener
	srv   *http.Server
	src   *certSource // the daemon's own certificate; nil on a plain door
	spec  doorSpec
	pages *relayPages // the paid page grant on the relay door only

	mu    sync.Mutex
	conns map[net.Conn]struct{} // the WebSockets open through this door, which closing it ends
}

// hold keeps c to close with the door; false when the door is already closed.
func (l *networkListener) hold(c net.Conn) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conns == nil {
		return false
	}
	l.conns[c] = struct{}{}
	return true
}

func (l *networkListener) drop(c net.Conn) {
	l.mu.Lock()
	delete(l.conns, c)
	l.mu.Unlock()
}

// close stops the door and ends every connection open through it: a host no longer chosen serves no one.
func (l *networkListener) close() {
	l.srv.Close()
	l.mu.Lock()
	conns := l.conns
	l.conns = nil
	l.mu.Unlock()
	for c := range conns {
		c.Close()
	}
}

// Fingerprint is the sha256 of the certificate the listener presents now, for the pairing QR.
func (n *networkListener) Fingerprint() string {
	if n.src == nil {
		return "" // a plain door: nothing to pin
	}
	c, err := n.src.get()
	if err != nil || len(c.Certificate) == 0 {
		return ""
	}
	sum := sha256.Sum256(c.Certificate[0])
	return hex.EncodeToString(sum[:])
}

// certSource is the certificate a listener presents, read from -cert and -key and read again when either file changes, so
// a renewed certificate (tailscale cert) is served without a restart.
type certSource struct {
	certFile, keyFile string
	mu                sync.Mutex
	cert              *tls.Certificate
	stamp             [2]time.Time
}

func (s *certSource) get() (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var stamp [2]time.Time
	for i, f := range []string{s.certFile, s.keyFile} {
		st, err := os.Stat(f)
		if err != nil {
			return s.cert, err
		}
		stamp[i] = st.ModTime()
	}
	if s.cert != nil && stamp == s.stamp {
		return s.cert, nil
	}
	c, err := tls.LoadX509KeyPair(s.certFile, s.keyFile)
	if err != nil {
		if s.cert != nil {
			return s.cert, nil // a half-written renewal: keep serving the last good one
		}
		return nil, err
	}
	s.cert, s.stamp = &c, stamp
	return s.cert, nil
}

// doorSpec is how the door on one IP is served.
type doorSpec struct {
	tls bool        // with the daemon's own certificate (-cert, or the one made for the LAN), its fingerprint pinned by a pairing
	ts  *certSource // Tailscale's own certificate for the MagicDNS name, answered beside plain HTTP (its first arrival reopens the door); nil for none
	web bool        // the web page is served: on loopback and Tailscale, never on Wi-Fi, where a browser could not tell a fake server
}

// netDoors is the network listener: a door on each IP the hosts in demand are served on, all serving one server. While network_addresses is
// unset a host is in demand while a live pairing code or a paired device names it, so with neither only loopback is served; set (tests and
// servers), the hosts it lists are. The doors are made again as demand, the setting or this machine's interfaces change, without a restart.
type netDoors struct {
	d        *Daemon
	cfg      Config
	rs       *rpc.Server
	port     string
	ui       http.Handler // the web page every door serves; nil serves none
	src      *certSource  // the certificate a TLS door presents
	signerMu sync.Mutex
	signer   *mldsa.PrivateKey // the ML-DSA-65 key the door signs its connections with; nil until first needed
	ts       *tsCert
	stop     chan struct{}
	lan      lanAdvert // the announcement of the door on the LAN (Config.Discoverable)

	relistening  sync.Mutex // one relisten at a time, so an older want is never applied over a newer one
	mu           sync.Mutex
	open         map[string]*networkListener // by the IP it binds
	served       []netAddress                // the hosts a door is open for, in the setting's order
	magicDNS     map[string]string           // a Tailscale IP's MagicDNS name, by the IP
	chosen       bool                        // network_addresses was set at the last relisten
	picked       string                      // the host a pairing names when it names none; "" for the default door
	devHosts     []string                    // the paired devices' hosts at the last read that worked
	removedHosts []string                    // the hosts of devices removed within removedDoorWindow, at the last read that worked
	relay        *relayDoor                  // this master's door on the relay, while it is signed in as an owner machine
	closed       bool
	phones       phoneDoors
}

const loopback = "127.0.0.1"

// relistenEvery is how often the doors are checked against the interfaces, so a Wi-Fi address that comes or goes is served or dropped.
var relistenEvery = 5 * time.Second

// listenNetwork opens the doors and sets d.net.
func listenNetwork(cfg Config, d *Daemon) (*netDoors, error) {
	if err := checkBind(cfg.Listen); err != nil {
		return nil, err
	}
	if cfg.plain() && chosenHosts(cfg.addressesHome()) == nil { // refused now, though the door opens only on demand
		if err := checkPlainStart(cfg.Listen, cfg.ifaces); err != nil {
			return nil, err
		}
	}
	_, port, _ := net.SplitHostPort(cfg.Listen)
	n := &netDoors{d: d, cfg: cfg, port: port, rs: d.newServer("network"), open: map[string]*networkListener{}, stop: make(chan struct{})}
	n.rs.Wrap("hello", n.notePhone)
	n.ts = &tsCert{dir: filepath.Join(cfg.Home, "network"), ready: func() { n.relisten() }, get: cfg.fetchTailscaleCert}
	if cfg.WebDir != "" {
		var err error
		if n.ui, err = webUI(cfg.WebDir); err != nil {
			return nil, fmt.Errorf("web UI directory: %w", err)
		}
	}
	if !cfg.plain() {
		n.src = &certSource{certFile: cfg.CertFile, keyFile: cfg.KeyFile}
		if _, err := n.src.get(); err != nil {
			return nil, fmt.Errorf("network listener certificate: %w", err)
		}
	}
	d.dev.DefaultHost = n.defaultHost
	d.dev.DoorFor = n.openDoor
	d.dev.Candidates = n.candidateHosts
	// After the reply: a revoke can close the door the revoking call came through.
	d.dev.Changed = func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.closing {
			return
		}
		d.wg.Add(1) // Close waits for it: it reads the board
		go func() {
			defer d.wg.Done()
			if err := n.relisten(); err != nil {
				cfg.Log("network listener: %v", err)
			}
		}()
	}
	changed := d.dev.Changed
	d.dev.Changed = func() {
		changed()
		if _, err := d.refreshRelayKeys(nil, keptRegistrations); err != nil {
			cfg.Log("relay: the owner machines' keys were not refreshed: %v", err)
		}
	}
	d.net = n
	if err := n.relisten(); err != nil {
		n.close()
		d.net = nil
		return nil, err
	}
	go n.watch()
	return n, nil
}

// watch makes the doors again each relistenEvery.
func (n *netDoors) watch() {
	t := time.NewTicker(relistenEvery)
	defer t.Stop()
	for {
		select {
		case <-n.stop:
			return
		case <-t.C:
			n.relisten()
			n.tellPhones()
		}
	}
}

// want is the hosts to serve and how the door on each IP is served: while network_addresses is unset, each host of this machine a live
// code or a paired device names (the -listen one first); set, each chosen host this machine has an address for now, and Handline's pick
// for a pairing (pickHost) when no door is named for it. picked is that pick, unless -advertise names the address. names is this machine's
// MagicDNS name by its Tailscale IP. There is always a plain loopback door for the desktop app.
func (n *netDoors) want() (hosts []netAddress, specs map[string]doorSpec, names map[string]string, picked string, chosen bool) {
	hosts, specs, names, picked, chosen = n.wantAll(n.demand())
	return hosts, specs, names, picked, chosen
}

// removedDoorWindow is how long a removed device's host stays in demand, so a Mac removed while it was the last one still reaches this
// master to be told so: its token gets the refusal and nothing else, as any unknown token does.
const removedDoorWindow = 10 * time.Minute

// demand is the hosts a live code or a paired device names: a device paired before addresses were kept names the -listen door. A joined
// machine or a phone also demands every door it may be told of (doorList), and follows this machine to another network (wifiMoved). A failed read
// of the devices keeps the hosts of the last one, so a busy database closes no door. nil, every host, for doors of no daemon.
func (n *netDoors) demand() []string {
	if n.d == nil || n.d.dev == nil {
		return nil
	}
	m := n.d.dev
	if ds, err := m.Devices(); err == nil {
		hosts := []string{}
		for _, dv := range ds {
			if m.Self != "" && dv.Node == m.Self { // the master's own device came through no door
				continue
			}
			host := cmp.Or(dv.Address, n.pairedBefore())
			hosts = append(hosts, host)
			if dv.Node != "" || isPhone(dv.Kind) {
				hosts = append(hosts, n.wifiMoved(host)...)
				hosts = append(hosts, n.defaultHost())
				hosts = append(hosts, n.candidateHosts()...) // a joined machine or a phone finds this one at any of them
			}
		}
		n.devHosts = hosts // only relisten calls this, one at a time
	}
	if removed, err := (dbpkg.DeviceStore{DB: n.d.db}).RemovedDoors(time.Now().Add(-removedDoorWindow).Unix()); err == nil {
		n.removedHosts = nil
		for _, door := range removed {
			n.removedHosts = append(n.removedHosts, cmp.Or(door.Address, n.pairedBefore()))
			if door.Machine {
				n.removedHosts = append(n.removedHosts, n.defaultHost())
			}
		}
	}
	return append(append(m.Hosts(), n.devHosts...), n.removedHosts...)
}

// wifiMoved is this machine's Wi-Fi addresses when host is a Wi-Fi address it no longer has, else none. A device paired over Wi-Fi
// finds the machine on the next network by the announcement of its door, so that door is served there, as the pick's is on a machine
// without Tailscale and name.local's is when chosen. A chosen list serves what it names, whatever is demanded. -advertise's address
// is one the machine need not hold (a forwarded port), so its absence says nothing.
func (n *netDoors) wifiMoved(host string) []string {
	adv, _, _ := net.SplitHostPort(n.cfg.Advertise)
	if ip := net.ParseIP(host); ip == nil || !ip.IsPrivate() || host == adv {
		return nil
	}
	var lan []string
	for _, a := range n.cfg.addressesNow() {
		if a.Host == host {
			return nil
		}
		if a.Kind == kindLAN {
			lan = append(lan, a.Host)
		}
	}
	return lan
}

// demanded says whether a host of demand names a: its host, a Tailscale IP's MagicDNS name, or -advertise for the -listen door.
func (n *netDoors) demanded(a netAddress, demand []string, names map[string]string) bool {
	adv, _, _ := net.SplitHostPort(n.cfg.Advertise)
	for _, h := range demand {
		if h == a.Host || a.Kind == kindTailscale && names[a.Host] == h || adv != "" && h == adv && a.Host == n.listenHost() {
			return true
		}
	}
	return false
}

// listenHost is the -listen IP.
func (n *netDoors) listenHost() string {
	host, _, _ := net.SplitHostPort(n.cfg.Listen)
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return host
}

// wantAll is want for demand (nil serves every host, as a master would: OwnDoor).
func (n *netDoors) wantAll(demand []string) (hosts []netAddress, specs map[string]doorSpec, names map[string]string, picked string, chosen bool) {
	specs = map[string]doorSpec{loopback: {web: true}} // the desktop app's door
	all := n.cfg.addressesNow()
	// the master's door for runners (master.go) is the plain one; Tailscale is asked only while its address is up
	https := n.ts != nil && n.cfg.plain() && slices.ContainsFunc(all, func(a netAddress) bool { return a.Kind == kindTailscale }) && n.cfg.tailnetHTTPS()
	have := map[string]netAddress{}
	names = map[string]string{}
	for _, a := range all {
		have[a.Host] = a
		if a.Kind == kindTailscaleName {
			for _, ip := range a.IPs {
				names[ip.String()] = a.Host
			}
		}
	}
	list := chosenHosts(n.cfg.addressesHome())
	chosen = list != nil
	listen := n.listenHost()
	if !chosen {
		ip := net.ParseIP(listen) // checkBind made it an IP literal
		a := have[listen]
		a.Host, a.IPs = listen, []net.IP{ip}
		if a.Kind == "" && tailscaleV4.Contains(ip) {
			a.Kind = kindTailscale
		}
		down := n.cfg.plain() && tailscaleV4.Contains(ip) && !n.tailscaleUp(ip)             // the VPN is off: loopback serves, and the door opens when its address is back
		if !down && (demand == nil || listen == loopback || n.demanded(a, demand, names)) { // loopback's is the desktop app's door
			hosts = append(hosts, a)
			specs[a.Host] = doorSpec{tls: !n.cfg.plain(), web: ip.IsLoopback() || a.Kind == kindTailscale || !n.cfg.plain()}
		}
		for _, o := range all {
			if demand != nil && o.Host != listen && n.demanded(o, demand, names) {
				hosts = append(hosts, o)
			}
		}
		if n.cfg.Advertise == "" {
			picked = pickHost(all)
		}
	} else if len(list) > 0 { // an empty choice serves nothing, not even a pick
		picked = pickHost(all)
	}
	for _, h := range list {
		if a, ok := have[h]; ok {
			hosts = append(hosts, a)
		}
	}
	if a, ok := have[picked]; ok && (chosen || demand == nil) && !slices.ContainsFunc(hosts, func(h netAddress) bool { return h.Host == picked }) {
		hosts = append(hosts, a)
	}
	n.specsForHosts(hosts, specs, names, chosen, listen, https)
	return hosts, specs, names, picked, chosen
}

func (n *netDoors) specsForHosts(hosts []netAddress, specs map[string]doorSpec, names map[string]string, chosen bool, listen string, https bool) {
	wifi := map[string]bool{}
	for _, a := range hosts {
		for _, ip := range a.IPs {
			k := ip.String()
			spec := specs[k]
			if chosen || a.Host != listen {
				spec.tls = spec.tls || !a.plain(n.cfg)
				// A self-made certificate on Wi-Fi serves no page: a browser's warning for it cannot tell a fake server from this Mac.
				wifi[k] = wifi[k] || n.cfg.plain() && (a.Kind == kindLAN || a.Kind == kindMDNS)
				spec.web = !wifi[k]
			}
			if name := names[k]; https && !spec.tls && name != "" && (a.Kind == kindTailscale || a.Kind == kindTailscaleName) {
				spec.ts = n.ts.source(name, n.cfg.Log)
			}
			specs[k] = spec
		}
	}
}

// relisten opens the doors wanted and closes the rest. The loopback door that cannot be bound is the error: without it the desktop app
// loads forever. Any other that cannot be bound is logged and tried again on the next round.
func (n *netDoors) relisten() error {
	n.relistening.Lock()
	defer n.relistening.Unlock()
	defer func() {
		if n.d != nil && n.d.net == n && n.d.moves() {
			if err := n.d.keepOwnDoor(); err != nil {
				n.cfg.Log("master: its door was not kept: %v", err)
			}
			if n.cfg.Discoverable {
				addrs, fp := n.d.lanDoor()
				n.lan.set(n.d.nodes.Self, addrs, fp, n.cfg.Log)
			}
		}
	}()
	hosts, want, names, picked, chosen := n.want()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return nil
	}
	for ip, l := range n.open {
		if spec, ok := want[ip]; !ok || spec != l.spec {
			l.close()
			delete(n.open, ip)
			n.cfg.Log("network listener on %s closed", l.ln.Addr())
		}
	}
	var failed error
	for ip, spec := range want {
		if n.open[ip] != nil {
			continue
		}
		l, err := n.listen(ip, spec)
		if err != nil {
			n.cfg.Log("network listener on %s: %v", ip, err)
			if net.ParseIP(ip).IsLoopback() { // the desktop app's door
				failed = err
			}
			continue
		}
		n.open[ip] = l
	}
	n.served = n.served[:0]
	for _, a := range hosts {
		if n.servesLocked(a) {
			n.served = append(n.served, a)
		}
	}
	n.chosen, n.magicDNS, n.picked = chosen, names, picked
	return failed
}

// servesLocked says whether every IP of a has an open door. Called with n.mu held.
func (n *netDoors) servesLocked(a netAddress) bool {
	for _, ip := range a.IPs {
		if n.open[ip.String()] == nil {
			return false
		}
	}
	return len(a.IPs) > 0
}

func (n *netDoors) listen(ip string, spec doorSpec) (*networkListener, error) {
	addr := net.JoinHostPort(ip, n.port)
	if err := checkBind(addr); err != nil {
		return nil, err
	}
	l := &networkListener{conns: map[net.Conn]struct{}{}, spec: spec}
	var err error
	if spec.tls {
		if l.src, err = n.tlsSource(); err != nil {
			return nil, err
		}
		src := l.src
		l.ln, err = (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
		if err == nil {
			if ip != "127.0.0.1" {
				l.ln = netgate.Listen(l.ln)
			}
			l.ln = tls.NewListener(l.ln, &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return src.get() }, MinVersion: tls.VersionTLS13})
		}
	} else {
		// A plain door is never served anywhere the tailnet (or loopback, for a local proxy) is not the only way in.
		if err := checkPlainBind(addr, n.cfg.ifaces); err != nil {
			return nil, err
		}
		l.ln, err = (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
		if err == nil && ip != "127.0.0.1" {
			l.ln = netgate.Listen(l.ln)
		}
		if err == nil && spec.ts != nil {
			src := spec.ts
			l.ln = plainOrTLS(l.ln, &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return src.get() },
				MinVersion: tls.VersionTLS13})
		}
	}
	if err != nil {
		return nil, err
	}
	up := websocket.Upgrader{CheckOrigin: n.pageOrigin} // a browser page this door or an owner's machine served; the token decides the rest
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", n.serveRPC(l, &up, ip))
	mux.HandleFunc("/port", func(w http.ResponseWriter, r *http.Request) { n.servePort(l, &up, w, r) })
	mux.HandleFunc("/running", func(w http.ResponseWriter, r *http.Request) { n.serveRunning(l, &up, w, r) })
	mux.HandleFunc("/identity", n.serveIdentity)
	mux.HandleFunc("/webtab", func(w http.ResponseWriter, r *http.Request) { n.backWebTab(l, &up, w, r) })
	if n.ui != nil && spec.web {
		mux.Handle("/", n.ui)
	}
	l.srv = &http.Server{Handler: mux, ReadHeaderTimeout: rpc.RecvTimeout}
	go func() { _ = l.srv.Serve(l.ln) }()
	switch {
	case spec.tls:
		n.cfg.Log("network listener on %s, certificate %s", l.ln.Addr(), l.Fingerprint())
	case spec.ts != nil:
		n.cfg.Log("network listener on %s, plain HTTP and Tailscale's certificate", l.ln.Addr())
	default:
		n.cfg.Log("network listener on %s, plain HTTP (no certificate)", l.ln.Addr())
	}
	return l, nil
}

// serveRPC serves the JSON-RPC WebSocket of the door l, whose IP is door (rpc.RelayDoor for the relay's).
func (n *netDoors) serveRPC(l *networkListener, up *websocket.Upgrader, door string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		c := ws.UnderlyingConn()
		if !n.d.trackWS(c) {
			ws.Close()
			return
		}
		defer n.d.untrack(c)
		if !l.hold(c) {
			ws.Close()
			return
		}
		defer l.drop(c)
		tr := traffic.Wrap(rpc.NewWSTransport(ws), &n.d.traffic, n.d.deviceKind)
		if k, ok := c.(interface{ PeerKey() []byte }); ok && door == rpc.RelayDoor {
			n.rs.ServeRelay(tr, remoteHost(r.RemoteAddr), relay.EncodeKey(k.PeerKey()), func() { ws.Close() })
			return
		}
		n.rs.ServeNet(tr, remoteHost(r.RemoteAddr), door, func() { ws.Close() })
	}
}

// serveIdentity is the door's /identity: its ML-DSA-65 key and its signature of this connection, in the headers of an empty answer. A
// machine paired with the key's fingerprint asks for it on the connection it then calls over, and sends nothing of its own before it has
// checked it (internal/doorsig): a certificate alone is ECDSA, which a quantum computer could forge while the connection is made.
func (n *netDoors) serveIdentity(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil {
		http.NotFound(w, r)
		return
	}
	key, err := n.doorKey()
	if err == nil {
		err = doorsig.Sign(key, *r.TLS, w.Header())
	}
	if err != nil {
		n.cfg.Log("network listener: the door's identity was not signed: %v", err)
		http.Error(w, "no identity", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// doorKey is this machine's door identity key, read from the protected store the first time it is needed.
func (n *netDoors) doorKey() (*mldsa.PrivateKey, error) {
	n.signerMu.Lock()
	defer n.signerMu.Unlock()
	if n.signer == nil {
		key, err := accountsrv.DoorSigner(n.cfg.Home)
		if err != nil {
			return nil, err
		}
		n.signer = key
	}
	return n.signer, nil
}

// signerFingerprint is the fingerprint of the identity key a pairing link names beside the certificate's: for a door of its own certificate.
func (n *netDoors) signerFingerprint(l *networkListener) string {
	if l.src == nil {
		return ""
	}
	key, err := n.doorKey()
	if err != nil {
		n.cfg.Log("network listener: no identity key for the pairing link: %v", err)
		return ""
	}
	return doorsig.Fingerprint(key.PublicKey())
}

// tlsSource is -cert and -key when given, else the certificate the daemon made for its LAN doors (made the first time one is needed).
func (n *netDoors) tlsSource() (*certSource, error) {
	if n.src != nil {
		return n.src, nil
	}
	crt, key, err := ensureLANCert(n.cfg.Home, n.cfg.addressesNow())
	if err != nil {
		return nil, fmt.Errorf("network listener certificate: %w", err)
	}
	n.src = &certSource{certFile: crt, keyFile: key}
	if _, err := n.src.get(); err != nil {
		n.src = nil
		return nil, fmt.Errorf("network listener certificate: %w", err)
	}
	return n.src, nil
}

// door is the door that serves host. "" is the door a pairing names by default: -advertise (or the -listen door) while
// network_addresses is unset, else the first LAN host served, else the first chosen host served.
func (n *netDoors) door(host string) (devices.Door, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if host == "" && n.chosen {
		host = n.firstLAN()
	}
	for _, a := range n.served {
		l := n.open[a.IPs[0].String()]
		if l == nil {
			continue
		}
		name := n.nameLocked(a, l)
		bound := l.ln.Addr().String()
		_, port, _ := net.SplitHostPort(bound)
		addr := net.JoinHostPort(name, port)
		if !n.chosen && a.Host == n.listenHost() && n.cfg.Advertise != "" {
			advHost, _, _ := net.SplitHostPort(n.cfg.Advertise)
			if host == "" || host == advHost {
				addr = n.cfg.Advertise
			}
			if host == advHost {
				host = ""
			}
		}
		if host == "" || host == a.Host || host == name {
			ips := make([]string, len(a.IPs))
			for j, ip := range a.IPs {
				ips[j] = ip.String()
			}
			return devices.Door{Addr: addr, Fingerprint: l.Fingerprint(), Signer: n.signerFingerprint(l), TLS: l.src != nil || l.spec.ts != nil, Web: n.ui != nil && l.spec.web, IPs: ips}, true
		}
	}
	return devices.Door{}, false
}

// nameLocked is the host a pairing for a names: its MagicDNS name when a is a Tailscale IP served plain or on Tailscale's certificate (an
// app trusts a link with no fingerprint only for *.ts.net, and the certificate is the name's), else a.Host. The caller holds n.mu.
func (n *netDoors) nameLocked(a netAddress, l *networkListener) string {
	if name := n.magicDNS[a.Host]; name != "" && a.Kind == kindTailscale && l.src == nil {
		return name
	}
	return a.Host
}

// firstLAN is the first served LAN host, "" when none is. The caller holds n.mu.
func (n *netDoors) firstLAN() string {
	for _, a := range n.served {
		if a.Kind == kindLAN {
			return a.Host
		}
	}
	return ""
}

// hosts is every host a door is open for, the one a pairing names by default first.
func (n *netDoors) hosts() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := []string{}
	if listen := n.listenHost(); !n.chosen && slices.ContainsFunc(n.served, func(a netAddress) bool { return a.Host == listen }) {
		if adv, _, err := net.SplitHostPort(n.cfg.Advertise); err == nil && adv != listen {
			out = append(out, adv)
		}
	}
	lan := ""
	if n.chosen {
		if lan = n.firstLAN(); lan != "" {
			out = append(out, lan)
		}
	}
	seen := map[string]bool{lan: true}
	for _, a := range n.served {
		for _, h := range []string{a.Host, n.nameLocked(a, n.open[a.IPs[0].String()])} {
			if !seen[h] {
				seen[h] = true
				out = append(out, h)
			}
		}
	}
	return out
}

// candidateHosts is every host of this machine that another machine may dial for it: each address it has now (Wi-Fi, wired, its
// name.local, its Tailscale name and IP), or only the ones the founder chose when they chose, and none while -advertise names the address. Plain mode serves only the Tailscale ones.
func (n *netDoors) candidateHosts() []string {
	if n.cfg.Advertise != "" { // the founder named the one address this machine is reached at
		return nil
	}
	chosen := chosenHosts(n.cfg.addressesHome())
	var out []string
	for _, a := range n.cfg.addressesNow() {
		if chosen != nil && !slices.Contains(chosen, a.Host) || n.cfg.plain() && !a.plain(n.cfg) {
			continue
		}
		out = append(out, a.Host)
	}
	return out
}

// doorList is the doors this machine serves now, the one a pairing names first, and the fingerprint they present: each address of
// candidateHosts that a door serves in the same way (one certificate). It reads the doors open now and opens none.
func (d *Daemon) doorList() ([]string, string) {
	n := d.net
	if n == nil {
		return nil, ""
	}
	first, ok := n.door(n.defaultHost())
	if !ok {
		return nil, ""
	}
	addrs := []string{first.Addr}
	for _, host := range n.candidateHosts() {
		if other, ok := n.door(host); ok && other.TLS == first.TLS && other.Fingerprint == first.Fingerprint && !slices.Contains(addrs, other.Addr) {
			addrs = append(addrs, other.Addr)
		}
	}
	return addrs, first.Fingerprint
}

// pairedBefore is the host a device paired before addresses were kept was given: -advertise, else the -listen host.
func (n *netDoors) pairedBefore() string {
	addr := n.cfg.Advertise
	if addr == "" {
		addr = n.cfg.Listen
	}
	host, _, _ := net.SplitHostPort(addr)
	return host
}

// machineDoorHost picks a door other machines can reach; an implicit loopback is only the app's door.
func (n *netDoors) machineDoorHost(picked string, chosen bool, hosts []netAddress) string {
	if picked != "" {
		return picked
	}
	if chosen {
		for _, host := range hosts {
			if host.Kind == kindLAN {
				return host.Host
			}
		}
		if len(hosts) > 0 {
			return hosts[0].Host
		}
		return ""
	}
	if n.cfg.Advertise != "" {
		host, _, _ := net.SplitHostPort(n.cfg.Advertise)
		return host
	}
	host := n.listenHost()
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return ""
	}
	return host
}

// defaultHost is devices.Manager.DefaultHost, the same host a runner would serve after a move.
func (n *netDoors) defaultHost() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.machineDoorHost(n.picked, n.chosen, n.served)
}

// openDoor is devices.Manager.DoorFor: the door serving host, opened by a relisten when none is (the caller has put host in demand).
func (n *netDoors) openDoor(host string) (devices.Door, bool) {
	if d, ok := n.door(host); ok {
		return d, true
	}
	if err := n.relisten(); err != nil {
		n.cfg.Log("network listener: %v", err)
	}
	return n.door(host)
}

// pickHost is the host a pairing names: this machine's Tailscale name while Tailscale is up, its Tailscale IP when the name was not read,
// else its first Wi-Fi (LAN) address; "" with none.
func pickHost(all []netAddress) string {
	ip, lan := "", ""
	for _, a := range all {
		switch {
		case a.Kind == kindTailscaleName:
			return a.Host
		case a.Kind == kindTailscale && ip == "":
			ip = a.Host
		case a.Kind == kindLAN && lan == "":
			lan = a.Host
		}
	}
	return cmp.Or(ip, lan)
}

func (n *netDoors) close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.closed {
		n.closed = true
		close(n.stop)
	}
	for ip, l := range n.open {
		l.close()
		delete(n.open, ip)
	}
	n.served = nil
	n.stopRelayLocked()
	n.lan.close()
}

// plain is plain mode: a listener given no certificate serves plain HTTP/ws, and only on a Tailscale or loopback address.
func (c Config) plain() bool { return c.CertFile == "" && c.KeyFile == "" }

func (c Config) addressesHome() string {
	if c.AddressesHome != "" {
		return c.AddressesHome
	}
	return c.Home
}

// ifaceAddr is one IPv4 address of one network interface.
type ifaceAddr struct {
	Name string
	IP   net.IP
}

// osInterfaces lists the machine's interface addresses.
func osInterfaces() ([]ifaceAddr, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []ifaceAddr
	for _, i := range ifs {
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				out = append(out, ifaceAddr{i.Name, n.IP})
			}
		}
	}
	return out, nil
}

// tailscaleIPs are the addresses held by the Tailscale interface itself (utun* on macOS, tailscale* elsewhere) in
// 100.64.0.0/10. The range alone is not enough: carrier-grade NAT hands it out on ordinary LAN and Wi-Fi interfaces.
func tailscaleIPs(ifaces func() ([]ifaceAddr, error)) ([]net.IP, error) {
	all, err := ifaces()
	if err != nil {
		return nil, err
	}
	var ips []net.IP
	for _, a := range all {
		name := strings.ToLower(a.Name)
		if (strings.HasPrefix(name, "utun") || strings.HasPrefix(name, "tailscale")) && tailscaleV4.Contains(a.IP) {
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return nil, errors.New("no VPN interface (utun*, tailscale*) has an address in 100.64.0.0/10; plain HTTP without -cert and -key serves nowhere else")
	}
	return ips, nil
}

// plainAddr completes ":PORT" with the Tailscale address; a given host is left for checkPlainBind to judge.
func plainAddr(listen string, ifaces func() ([]ifaceAddr, error)) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", fmt.Errorf("network listener address %q: %w (want :PORT or ADDR:PORT)", listen, err)
	}
	if host != "" {
		return listen, nil
	}
	ips, err := tailscaleIPs(ifaces)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(ips[0].String(), port), nil
}

// checkPlainStart is checkPlainBind for the start: a Tailscale-range address the VPN does not hold now passes, since the daemon then
// serves loopback only and opens that door when the address returns (the door itself is checked by checkPlainBind when it binds).
func checkPlainStart(addr string, ifaces func() ([]ifaceAddr, error)) error {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		if ip := net.ParseIP(host); ip != nil && tailscaleV4.Contains(ip) {
			return nil
		}
	}
	return checkPlainBind(addr, ifaces)
}

// tailscaleUp says whether a VPN interface holds ip now.
func (n *netDoors) tailscaleUp(ip net.IP) bool {
	ips, _ := tailscaleIPs(n.cfg.ifaces)
	return slices.ContainsFunc(ips, ip.Equal)
}

// checkPlainBind admits only an address of the Tailscale interface, or loopback for a local proxy such as `tailscale serve`.
func checkPlainBind(addr string, ifaces func() ([]ifaceAddr, error)) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() {
			return nil
		}
		ips, _ := tailscaleIPs(ifaces)
		for _, t := range ips {
			if t.Equal(ip) {
				return nil
			}
		}
	}
	return fmt.Errorf("network listener address %q: without -cert and -key the listener serves plain HTTP, which only a VPN interface address (100.64.0.0/10) or loopback may; any other address needs -cert and -key", addr)
}

// sameOrigin lets a call without an Origin through (a native client) and a browser's only from the page this
// listener served.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}

// servesHost says whether hostport, a request's Host, names this machine: an IP literal or localhost, a host or MagicDNS name a door
// serves (the name's first label too, as the tailnet resolves it), -advertise, or a name of the certificate the doors present. A browser
// that reaches a door under another name was led here by that name's DNS, and its page is that name's, not this door's.
func (n *netDoors) servesHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	if host == "" {
		return false
	}
	if net.ParseIP(host) != nil || strings.EqualFold(host, "localhost") {
		return true
	}
	adv, _, _ := net.SplitHostPort(n.cfg.Advertise)
	names := []string{adv}
	n.mu.Lock()
	for _, a := range n.served {
		names = append(names, a.Host)
	}
	for _, name := range n.magicDNS {
		label, _, _ := strings.Cut(name, ".")
		names = append(names, name, label)
	}
	src := n.src
	n.mu.Unlock()
	if slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, host) }) {
		return true
	}
	if src == nil {
		return false
	}
	c, err := src.get()
	return err == nil && c.Leaf != nil && c.Leaf.VerifyHostname(host) == nil
}

// pageOrigin lets a call without an Origin through (a native client). A browser's is taken only at a host of this machine (servesHost),
// from the page this door served (sameOrigin) or one an owner's machine served (its door in the node table): a browser that opened the
// master there follows it here once the master moves (Make master), with the same device token.
func (n *netDoors) pageOrigin(r *http.Request) bool {
	if r.Header.Get("Origin") == "" {
		return true
	}
	if !n.servesHost(r.Host) {
		return false
	}
	if sameOrigin(r) {
		return true
	}
	u, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || u.Host == "" {
		return false
	}
	doors, err := nodes.Doors(n.d.db, n.d.cfg.Home)
	if err != nil {
		return false
	}
	for _, d := range doors {
		if strings.EqualFold(d.Addr, u.Host) {
			return true
		}
	}
	return false
}

// remoteHost is who wrong pairing codes count against: a direct caller's IP, a relay caller's own device (relay:<device>), never the
// "relay" every relay address would split to.
func remoteHost(addr string) string {
	if strings.HasPrefix(addr, relay.Addr{}.Network()+":") {
		return addr
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}

func (d *Daemon) trackWS(c net.Conn) bool { return d.track(c) }

// checkBind refuses an address the listener must never take: only an IP literal of this machine's own LAN,
// Tailscale or loopback (never a wildcard, and never a public address), because a phone's door is not the internet's.
func checkBind(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("network listener address %q: %w", addr, err)
	}
	ip := net.ParseIP(host)
	switch {
	case ip == nil:
		return fmt.Errorf("network listener address %q: the host must be an IP address the daemon's own machine has on a LAN or VPN", addr)
	case ip.IsUnspecified():
		return fmt.Errorf("network listener address %q binds every interface; name the LAN or VPN address", addr)
	case ip.IsLoopback(), ip.IsPrivate(), ip.IsLinkLocalUnicast(), tailscaleV4.Contains(ip):
		return nil
	}
	return fmt.Errorf("network listener address %q is a public address; only loopback, LAN and VPN (100.64.0.0/10) addresses are served", addr)
}

var _, tailscaleV4, _ = net.ParseCIDR("100.64.0.0/10")
