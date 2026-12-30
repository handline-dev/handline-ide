package daemon

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/libp2p/zeroconf/v2"

	"github.com/handline/handline/go/internal/hlclient"
)

// lanAdvert keeps the DNS-SD announcement of the master's direct door on the LAN: service _handline._tcp, the door's port, and the
// fingerprint of its certificate as the TXT record fp=. A machine that joined finds the master by that fingerprint when none of its
// stored addresses answers. The announcement follows the door: it is made again when the port, the certificate or the addresses served
// change (the announcement holds the addresses it was made with), and withdrawn when there is no door.
type lanAdvert struct {
	register func(instance string, port int, fp string, ifaces []net.Interface) (stop func(), err error) // zeroconf's; a test's own

	mu     sync.Mutex
	stop   func()
	key    string // the port, fingerprint and addresses announced
	closed bool
}

func registerLAN(instance string, port int, fp string, ifaces []net.Interface) (func(), error) {
	srv, err := zeroconf.Register(instance, hlclient.LANService, "local.", port, []string{"fp=" + fp}, ifaces)
	if err != nil {
		return nil, err
	}
	return srv.Shutdown, nil
}

// set announces as instance the doors at addrs (host:port, one certificate with fingerprint fp), on the interfaces that hold them; no
// door or no fingerprint withdraws it.
func (a *lanAdvert) set(instance string, addrs []string, fp string, log func(string, ...any)) {
	port := 0
	if len(addrs) > 0 && fp != "" {
		if _, p, err := net.SplitHostPort(addrs[0]); err == nil {
			port, _ = strconv.Atoi(p)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := ""
	if port != 0 && !a.closed {
		key = fp + " " + strings.Join(slices.Sorted(slices.Values(addrs)), " ")
	}
	if key == a.key && (key == "") == (a.stop == nil) {
		return
	}
	if a.stop != nil {
		a.stop()
		a.stop = nil
	}
	a.key = ""
	if key == "" {
		return
	}
	register := a.register
	if register == nil {
		register = registerLAN
	}
	stop, err := register(instance, port, fp, interfacesOf(addrs))
	if err != nil {
		log("lan: the main computer's door is not announced on the network: %v", err)
		return
	}
	a.stop, a.key = stop, key
}

// interfacesOf is the network interfaces that have the IP of one of addrs; nil, which announces on all, when none is read.
func interfacesOf(addrs []string) []net.Interface {
	all, err := net.Interfaces()
	if err != nil {
		return nil
	}
	served := map[string]bool{}
	for _, a := range addrs {
		if host, _, err := net.SplitHostPort(a); err == nil {
			served[host] = true
		}
	}
	var out []net.Interface
	for _, i := range all {
		has, err := i.Addrs()
		if err != nil {
			continue
		}
		if slices.ContainsFunc(has, func(a net.Addr) bool { n, ok := a.(*net.IPNet); return ok && served[n.IP.String()] }) {
			out = append(out, i)
		}
	}
	return out
}

func (a *lanAdvert) close() {
	a.set("", nil, "", nil)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true // a relisten under way does not announce again
	if a.stop != nil {
		a.stop()
		a.stop, a.key = nil, ""
	}
}

// lanDoor is the doors served now that other machines on the LAN can dial and check by one certificate, one ip:port for each IP that
// is not loopback: those of the first host with a fingerprint, and of each other one presenting it. It reads what is served, not the
// hosts a pairing names: while Tailscale is up or -advertise is set those are Tailscale's, and its plain door has no fingerprint.
func (d *Daemon) lanDoor() (addrs []string, fp string) {
	n := d.net
	if n == nil {
		return nil, ""
	}
	for _, host := range n.hosts() {
		door, ok := n.door(host)
		if !ok || door.Fingerprint == "" || fp != "" && door.Fingerprint != fp {
			continue
		}
		_, port, err := net.SplitHostPort(door.Addr)
		if err != nil {
			continue
		}
		for _, at := range door.IPs {
			addr := net.JoinHostPort(at, port)
			if ip := net.ParseIP(at); ip == nil || ip.IsLoopback() || slices.Contains(addrs, addr) {
				continue
			}
			addrs, fp = append(addrs, addr), door.Fingerprint
		}
	}
	return addrs, fp
}
