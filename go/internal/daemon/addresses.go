package daemon

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/internal/adminwrites"
	"github.com/handline/handline/go/protocol/rpc"
)

// The kinds of address connection.addresses lists.
const (
	kindLAN           = "lan"            // a private IPv4 of a LAN or Wi-Fi interface
	kindTailscale     = "tailscale"      // the Tailscale interface's IPv4
	kindTailscaleName = "tailscale_name" // the MagicDNS name, served on the Tailscale IP
	kindMDNS          = "mdns"           // name.local, served on every LAN IP
)

// netAddress is one host this machine can be reached on, and the IPs a listener binds to serve it.
type netAddress struct {
	Host, Kind, Iface string
	IPs               []net.IP
}

// plain says whether the host is served without TLS: a Tailscale one is (the tailnet encrypts), unless the daemon was given a certificate.
func (a netAddress) plain(cfg Config) bool {
	return cfg.plain() && (a.Kind == kindTailscale || a.Kind == kindTailscaleName)
}

// machineView is what a test has one daemon read in place of its machine (the hosts, whether the tailnet gives HTTPS, a Tailscale
// certificate's fetch), so it reaches no other daemon, nor one left running by a test before it. Each is the machine's until set.
type machineView struct {
	hosts atomic.Pointer[[]netAddress]
	https atomic.Pointer[func() bool]
	fetch atomic.Pointer[func(name, crt, key string) error]
}

func (m *machineView) setHosts(hosts []netAddress)                  { m.hosts.Store(&hosts) }
func (m *machineView) setHTTPS(f func() bool)                       { m.https.Store(&f) }
func (m *machineView) setFetch(f func(name, crt, key string) error) { m.fetch.Store(&f) }

// machineHosts is the hosts a daemon serves while no test set its own; TestMain replaces it once, before any test runs.
var machineHosts = func(c Config) []netAddress { return machineAddresses(c.ifaces) }

// addressesNow is every host this machine can be reached on now.
func (c Config) addressesNow() []netAddress {
	if c.machine != nil {
		if p := c.machine.hosts.Load(); p != nil {
			return *p
		}
	}
	return machineHosts(c)
}

// tailnetHTTPS is whether the tailnet gives this machine's name a certificate.
func (c Config) tailnetHTTPS() bool {
	if c.machine != nil {
		if p := c.machine.https.Load(); p != nil {
			return (*p)()
		}
	}
	return machineHTTPS()
}

// fetchTailscaleCert fetches the Tailscale certificate for name into crt and key.
func (c Config) fetchTailscaleCert(name, crt, key string) error {
	if c.machine != nil {
		if p := c.machine.fetch.Load(); p != nil {
			return (*p)(name, crt, key)
		}
	}
	return tailscaleCert(name, crt, key)
}

// ifaces lists the interface addresses: the machine's, or a test's.
func (c Config) ifaces() ([]ifaceAddr, error) {
	if c.interfaces != nil {
		return c.interfaces()
	}
	return osInterfaces()
}

// machineAddresses is every host this machine can be reached on from another device: no loopback and no public address.
func machineAddresses(ifaces func() ([]ifaceAddr, error)) []netAddress {
	all, err := ifaces()
	if err != nil {
		return nil
	}
	var out, lan []netAddress
	var ts *netAddress
	for _, a := range all {
		name := strings.ToLower(a.Name)
		switch {
		case (strings.HasPrefix(name, "utun") || strings.HasPrefix(name, "tailscale")) && tailscaleV4.Contains(a.IP):
			out = append(out, netAddress{Host: a.IP.String(), Kind: kindTailscale, Iface: a.Name, IPs: []net.IP{a.IP}})
			if ts == nil {
				ts = &out[len(out)-1]
			}
		case a.IP.IsPrivate():
			lan = append(lan, netAddress{Host: a.IP.String(), Kind: kindLAN, Iface: a.Name, IPs: []net.IP{a.IP}})
		}
	}
	if ts != nil {
		if n := tailscaleName(); n != "" {
			out = append(out, netAddress{Host: n, Kind: kindTailscaleName, Iface: ts.Iface, IPs: ts.IPs})
		}
	}
	out = append(lan, out...)
	if n := localName(); n != "" && len(lan) > 0 {
		m := netAddress{Host: n, Kind: kindMDNS}
		for _, l := range lan {
			m.IPs = append(m.IPs, l.IPs...)
		}
		out = append(out, m)
	}
	return out
}

// localName is this machine's name.local, which Bonjour answers on its LAN addresses; a variable so a test can name one.
var localName = func() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return ""
	}
	return strings.SplitN(h, ".", 2)[0] + ".local"
}

// tailscaleName is this machine's MagicDNS name out of `tailscale status --json`, or "". machineHTTPS says whether the tailnet gives
// that name a certificate (HTTPS on: the name is in CertDomains). A read that found the name is kept a minute, as the address list is read
// every few seconds; one that found none is not kept, so a read missed at start (Tailscale not ready yet) is made again at the next look,
// and a name once found stays through reads that find none for up to an hour: a pairing link without it names the IP, which no app trusts. Both are asked
// only while this machine has a Tailscale address, so a machine without one runs no Tailscale command.
var (
	tailscaleName = func() string { return tailscaleNow().name }
	machineHTTPS  = func() bool { return tailscaleNow().https } // TestMain replaces it once, before any test runs
)

type tailscaleSelf struct {
	name  string
	https bool
}

var tsSelf struct {
	mu   sync.Mutex
	self tailscaleSelf
	at   time.Time // the last read
	good time.Time // the last read that found the name
}

// tsKeep is how long a name found stays through reads that find none.
const tsKeep = time.Hour

func tailscaleNow() tailscaleSelf {
	tsSelf.mu.Lock()
	defer tsSelf.mu.Unlock()
	if tsSelf.self.name == "" || time.Since(tsSelf.at) >= time.Minute {
		now := time.Now()
		if got := tailscaleRead(); got.name != "" {
			tsSelf.self, tsSelf.good = got, now
		} else if now.Sub(tsSelf.good) >= tsKeep {
			tsSelf.self = got
		}
		tsSelf.at = now
	}
	return tsSelf.self
}

// tailscaleCommand is the Tailscale command line run with args and a TERM: without one the Mac app's command line starts the app's
// window instead and answers nothing, and a daemon the app starts has none.
func tailscaleCommand(ctx context.Context, cli string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, cli, args...)
	if os.Getenv("TERM") == "" {
		cmd.Env = append(os.Environ(), "TERM=dumb")
	}
	return cmd
}

// tailscaleRead is readTailscale; tests stand in for the command.
var tailscaleRead = readTailscale

// tailscaleCLIs are where the Tailscale command line is: on the PATH, or inside the Mac app.
var tailscaleCLIs = []string{"tailscale", "/Applications/Tailscale.app/Contents/MacOS/Tailscale"}

func readTailscale() tailscaleSelf {
	for _, cli := range tailscaleCLIs {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		out, err := tailscaleCommand(ctx, cli, "status", "--json").Output()
		cancel()
		if err != nil {
			continue
		}
		var st struct {
			Self        struct{ DNSName string }
			CertDomains []string
		}
		if json.Unmarshal(out, &st) != nil {
			continue
		}
		if n := strings.TrimSuffix(st.Self.DNSName, "."); strings.HasSuffix(n, ".ts.net") {
			return tailscaleSelf{name: n, https: slices.Contains(st.CertDomains, n)}
		}
	}
	return tailscaleSelf{}
}

// chosenHosts is the network_addresses setting: nil when unset, the hosts in their order otherwise (an empty list serves none).
func chosenHosts(home string) []string {
	v, set := usage.LoadConfig(home)[usage.NetworkAddressesKey]
	if !set || v == nil {
		return nil
	}
	hosts := []string{}
	if l, ok := v.([]any); ok {
		for _, h := range l {
			if s, ok := h.(string); ok && s != "" {
				hosts = append(hosts, s)
			}
		}
	}
	return hosts
}

// connectionAddresses is connection.addresses: every host this machine can be reached on, read now (interfaces come and go with Wi-Fi),
// whether a listener serves it and how.
func (d *Daemon) connectionAddresses(_ *rpc.Conn, _ map[string]any) (any, error) {
	items := []any{}
	for _, a := range d.cfg.addressesNow() {
		enc := "tls"
		if a.plain(d.cfg) {
			enc = "none"
		}
		listening := false
		if d.net != nil {
			_, listening = d.net.door(a.Host)
		}
		var medium any
		if m := mediumFor(a); m != "" {
			medium = m
		}
		items = append(items, map[string]any{"host": a.Host, "kind": a.Kind, "interface": a.Iface, "medium": medium, "listening": listening,
			"encryption": enc})
	}
	var chosen any
	if h := chosenHosts(d.cfg.addressesHome()); h != nil {
		chosen = h
	}
	return map[string]any{"addresses": items, "network_addresses": chosen}, nil
}

// netSetting is adminwrites.Network for this daemon: it reads d.net when called, as the writes are registered before the doors open.
type netSetting struct{ d *Daemon }

func (d *Daemon) networkSetting() adminwrites.Network { return netSetting{d} }

func (s netSetting) Known(hosts []string) error {
	have := map[string]bool{}
	names := []string{}
	for _, a := range s.d.cfg.addressesNow() {
		have[a.Host] = true
		names = append(names, a.Host)
	}
	for _, h := range hosts {
		if !have[h] {
			e := rpc.Refused(h+" is not a host "+s.d.ownName()+" can be reached on: one of "+strings.Join(names, ", "), "address", "")
			e.Data["addresses"] = names
			return e
		}
	}
	return nil
}

func (s netSetting) Relisten() []string {
	n := s.d.net
	cut := []string{}
	if n == nil {
		return cut
	}
	if err := n.relisten(); err != nil {
		s.d.cfg.Log("network listener: %v", err)
	}
	served := map[string]bool{}
	for _, h := range n.hosts() {
		served[h] = true
	}
	ds, err := s.d.dev.Devices()
	if err != nil {
		return cut
	}
	before := n.pairedBefore()
	for _, dv := range ds {
		host := dv.Address
		if host == "" {
			host = before
		}
		if !served[host] {
			cut = append(cut, dv.Name)
		}
	}
	return cut
}
