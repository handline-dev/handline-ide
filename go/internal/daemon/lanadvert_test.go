package daemon

import (
	"net"
	"slices"
	"testing"
)

// With Tailscale up and -advertise naming it, as the app starts the daemon, a pairing names the Tailscale door: the Wi-Fi door served
// beside it is still announced, at its IP, also when it was chosen by name.local.
func TestTheWiFiDoorBesideTailscaleIsAnnounced(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	at := func(ip string) []net.IP { return []net.IP{net.ParseIP(ip)} }
	tailnet := netAddress{Host: "100.64.0.1", Kind: kindTailscale, IPs: at("100.64.0.1")}
	mdns := netAddress{Host: "mac.local", Kind: kindMDNS, IPs: at("192.168.0.5")}
	wifi := netAddress{Host: "192.168.0.5", Kind: kindLAN, IPs: at("192.168.0.5")}
	crt, key, err := ensureLANCert(home, []netAddress{wifi})
	if err != nil {
		t.Fatal(err)
	}
	bound := func(src *certSource) *networkListener {
		ln, err := net.Listen("tcp", "127.0.0.1:0") // stands in for the door's address, which this machine does not have
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		return &networkListener{ln: ln, src: src}
	}
	secure := bound(&certSource{certFile: crt, keyFile: key})
	_, port, _ := net.SplitHostPort(secure.ln.Addr().String())
	for _, served := range [][]netAddress{{tailnet, wifi, mdns}, {tailnet, mdns}} {
		d := &Daemon{net: &netDoors{cfg: Config{Home: home, Listen: "100.64.0.1:7443", Advertise: "mac.ts.net:7443"},
			served: served, open: map[string]*networkListener{"100.64.0.1": bound(nil), "192.168.0.5": secure}}}
		addrs, fp := d.lanDoor()
		if want := []string{net.JoinHostPort("192.168.0.5", port)}; !slices.Equal(addrs, want) || fp == "" || fp != secure.Fingerprint() {
			t.Fatalf("served %v: announced %v %q, want %v", served, addrs, fp, want)
		}
	}
}

// The announcement follows the door: made once, made again when the port, the certificate or the address changes, withdrawn with no door or no certificate.
func TestTheDoorIsAnnouncedOnTheLANAndFollowsTheDoor(t *testing.T) {
	var made []string
	stopped := 0
	a := &lanAdvert{register: func(instance string, port int, fp string, _ []net.Interface) (func(), error) {
		made = append(made, instance+":"+fp)
		return func() { stopped++ }, nil
	}}
	log := func(string, ...any) {}
	a.set("n1", []string{"10.0.0.2:7443"}, "aa", log)
	a.set("n1", []string{"10.0.0.2:7443"}, "aa", log) // the same door: nothing again
	if len(made) != 1 || stopped != 0 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
	a.set("n1", []string{"10.0.0.2:7443"}, "bb", log) // another certificate
	if len(made) != 2 || stopped != 1 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
	a.set("n1", []string{"10.0.0.7:7443"}, "bb", log) // another address, as after a network change
	if len(made) != 3 || stopped != 2 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
	a.set("n1", []string{"10.0.0.2:7443"}, "", log) // no certificate to name: withdrawn
	if stopped != 3 {
		t.Fatalf("stopped %d", stopped)
	}
	a.set("n1", nil, "bb", log) // no door
	a.close()
	a.set("n1", []string{"10.0.0.2:7443"}, "bb", log) // closed: not announced again
	if len(made) != 3 || stopped != 3 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
}
