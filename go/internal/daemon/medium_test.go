package daemon

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// networksetup's ports, as a Mac mini lists them: its Ethernet, USB and Thunderbolt adapters that say Ethernet or LAN are ethernet, Wi-Fi
// (AirPort on older systems) is wifi, and a bridge or a bare Thunderbolt port is neither.
const macMiniPorts = `
Hardware Port: Ethernet
Device: en0
Ethernet Address: c8:80:6d:67:11:44

Hardware Port: Ethernet Adapter (en4)
Device: en4
Ethernet Address: 56:f3:1a:0f:67:86

Hardware Port: Thunderbolt Bridge
Device: bridge0
Ethernet Address: 02:00:00:00:00:00

Hardware Port: Wi-Fi
Device: en1
Ethernet Address: c8:80:6d:55:a7:c7

Hardware Port: Thunderbolt 1
Device: en2
Ethernet Address: 36:e4:cd:00:5f:40

Hardware Port: USB 10/100/1000 LAN
Device: en8
Ethernet Address: 00:e0:4c:68:00:01

Hardware Port: AirPort
Device: en9
Ethernet Address: 00:00:00:00:00:09

VLAN Configurations
===================
`

func TestAMacPortIsWiFiOrEthernetByItsName(t *testing.T) {
	t.Parallel()
	got := hardwarePorts(macMiniPorts)
	want := map[string]string{"en0": "ethernet", "en4": "ethernet", "en1": "wifi", "en8": "ethernet", "en9": "wifi"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestALinuxInterfaceIsWiFiByItsRadioAndEthernetOnlyAsACard(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for iface, files := range map[string][]string{
		"wlan0": {"wireless/", "type:1", "device/"}, "wlp2s0": {"phy80211/", "type:1", "device/"}, "eth0": {"type:1", "device/"},
		"docker0": {"type:1", "bridge/"}, "bond0": {"type:1", "device/", "bonding/"}, "veth1": {"type:1"}, "tun0": {"type:65534", "device/"},
	} {
		for _, f := range files {
			name, body, _ := strings.Cut(f, ":")
			p := filepath.Join(root, iface, name)
			if strings.HasSuffix(name, "/") {
				if err := os.MkdirAll(p, 0o755); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for iface, want := range map[string]string{"wlan0": "wifi", "wlp2s0": "wifi", "eth0": "ethernet", "docker0": "", "bond0": "", "veth1": "",
		"tun0": "", "gone0": ""} {
		if got := sysMedium(root, iface); got != want {
			t.Errorf("%s: %q, want %q", iface, got, want)
		}
	}
}

// connection.addresses names a LAN address's medium, and null for one that is neither and for every other kind, which is never asked.
func TestTheAddressesNameALANAddressMedium(t *testing.T) {
	was := mediumFor
	t.Cleanup(func() { mediumFor = was })
	asked := []string{}
	mediumFor = func(a netAddress) string {
		asked = append(asked, a.Host)
		if a.Kind == kindLAN && a.Iface == "en1" {
			return "wifi"
		}
		return was(a)
	}
	d, c := startDoors(t, false)
	serveOn(d, netAddress{Host: "192.168.0.5", Kind: kindLAN, Iface: "en1", IPs: loop},
		netAddress{Host: "10.0.0.3", Kind: kindLAN, Iface: "bridge0", IPs: loop}, netAddress{Host: "mac.local", Kind: kindMDNS, IPs: loop})
	res := call(t, c, "connection.addresses", `{}`)["result"].(map[string]any)
	got := map[string]any{}
	for _, a := range res["addresses"].([]any) {
		a := a.(map[string]any)
		got[a["host"].(string)] = a["medium"]
	}
	if want := map[string]any{"192.168.0.5": "wifi", "10.0.0.3": nil, "mac.local": nil}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// networksetup is run at most once a minute, whatever the reads between.
func TestThePortsAreReadOnceAMinute(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("networksetup is macOS's")
	}
	was := listPorts
	runs := 0
	listPorts = func() string { runs++; return macMiniPorts }
	t.Cleanup(func() {
		listPorts = was
		macPorts.mu.Lock()
		macPorts.media, macPorts.at = nil, time.Time{}
		macPorts.mu.Unlock()
	})
	macPorts.mu.Lock()
	macPorts.media, macPorts.at = nil, time.Time{}
	macPorts.mu.Unlock()
	if mediumOf("en1") != "wifi" || mediumOf("en0") != "ethernet" || runs != 1 {
		t.Fatalf("first reads: %d runs", runs)
	}
	macPorts.mu.Lock()
	macPorts.at = time.Now().Add(-time.Minute)
	macPorts.mu.Unlock()
	if mediumOf("en1") != "wifi" || runs != 2 {
		t.Fatalf("after a minute: %d runs", runs)
	}
}
