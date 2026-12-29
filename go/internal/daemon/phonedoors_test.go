package daemon

import (
	"strings"
	"testing"
)

// A paired phone keeps every door of this machine open, so the list it is told names the address the machine has after it moved.
func TestAPairedPhoneKeepsTheDoorsOfAnAddressThisMachineGains(t *testing.T) {
	t.Parallel()
	const noWeb = false
	d, _ := startDoors(t, noWeb, func(cfg *Config) { cfg.CertFile, cfg.KeyFile = writeCert(t, cfg.Home) })
	serveOn(d, netAddress{Host: "192.168.0.5", Kind: kindLAN, Iface: "en0", IPs: loop})
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	redeemAs(t, d, "Phone", "ios")

	serveOn(d, netAddress{Host: "10.0.0.9", Kind: kindLAN, Iface: "en5", IPs: loop})
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	if addrs, _ := d.doorList(); len(addrs) != 1 || !strings.HasPrefix(addrs[0], "10.0.0.9:") {
		t.Fatalf("doors %v", addrs)
	}
}
