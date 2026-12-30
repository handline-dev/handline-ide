package daemon

import (
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/devices"
)

// A phone or a joined Mac paired at a Wi-Fi address keeps a Wi-Fi door after the address changes, Tailscale up or not; a browser,
// which gets no page on Wi-Fi, does not.
func TestAWiFiDoorFollowsTheMachineForADevicePairedOverWiFi(t *testing.T) {
	t.Parallel()
	lan := func(ip string) netAddress {
		return netAddress{Host: ip, Kind: kindLAN, Iface: "en0", IPs: []net.IP{net.ParseIP(ip)}}
	}
	const noWeb = false
	for _, dv := range []struct {
		kind, node string
		follows    bool
	}{{kind: "ios", follows: true}, {kind: "server", node: "n-box", follows: true}, {kind: "web"}} {
		d, _ := startDoors(t, noWeb)
		serveOn(d, lan("10.9.9.1"), tsName)
		code, _, _ := d.dev.PairAt(time.Minute, devices.Door{Addr: "10.9.9.1:7443"}, "")
		if _, _, _, _, err := d.dev.RedeemReplacing(devices.Redeeming{Code: code, Name: "x", Kind: dv.kind, Node: dv.node}); err != nil {
			t.Fatal(err)
		}
		serveOn(d, lan("10.9.9.1"), lan("10.9.8.1"), tsName)
		if specs := wantedDoors(d); hasDoor(specs, "10.9.8.1") {
			t.Fatalf("%s: another network is served while the paired address is up", dv.kind)
		}
		serveOn(d, lan("10.9.9.2"), tsName)
		specs := wantedDoors(d)
		if spec, ok := specs["10.9.9.2"]; ok != dv.follows || ok && (!spec.tls || spec.web) {
			t.Fatalf("%s: door on the new address %v %+v, want %v", dv.kind, ok, spec, dv.follows)
		}
	}
}

// wantedDoors is the doors a running daemon wants now. want reads the board into the doors' cache, which their own relisten does too.
func wantedDoors(d *Daemon) map[string]doorSpec {
	d.net.relistening.Lock()
	defer d.net.relistening.Unlock()
	_, specs, _, _, _ := d.net.want()
	return specs
}

// -advertise may name a private address the machine never holds (a forwarded port): a device paired there opens no Wi-Fi door.
func TestAnAdvertisedAddressTheMachineLacksIsNoWiFiMove(t *testing.T) {
	t.Parallel()
	n := &netDoors{cfg: Config{Advertise: "10.9.9.1:7443", machine: hostsOf(netAddress{Host: "10.9.9.2", Kind: kindLAN})}}
	if got := n.wifiMoved("10.9.9.1"); got != nil {
		t.Fatalf("followed the advertised address: %v", got)
	}
	if got := n.wifiMoved("10.9.9.3"); len(got) != 1 {
		t.Fatalf("a Wi-Fi address that went was not followed: %v", got)
	}
}

func hasDoor(specs map[string]doorSpec, ip string) bool {
	_, ok := specs[ip]
	return ok
}
