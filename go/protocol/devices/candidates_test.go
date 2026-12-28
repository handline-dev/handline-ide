package devices

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// A pairing names its other doors in its link, each served as the first is, and its code redeems through any of them; a door served
// another way, or none, is left out.
func TestAPairingNamesTheOtherDoorsOfThisMachine(t *testing.T) {
	doors := map[string]Door{
		"studio.local": {Addr: "studio.local:7443", TLS: true, Fingerprint: "ab", IPs: []string{"192.168.0.5", "10.0.0.9"}},
		"192.168.0.5":  {Addr: "192.168.0.5:7443", TLS: true, Fingerprint: "ab", IPs: []string{"192.168.0.5"}},
		"10.0.0.9":     {Addr: "10.0.0.9:7443", TLS: true, Fingerprint: "ab", IPs: []string{"10.0.0.9"}},
		"100.64.0.2":   {Addr: "100.64.0.2:7443", Fingerprint: ""},
	}
	m := New(NewMemStore())
	var demanded []string
	m.DefaultHost = func() string { return "studio.local" }
	m.Candidates = func() []string {
		return []string{"studio.local", "192.168.0.5", "10.0.0.9", "100.64.0.2", "172.16.0.1"}
	}
	m.DoorFor = func(host string) (Door, bool) {
		demanded = append(demanded, m.Hosts()...)
		d, ok := doors[host]
		return d, ok
	}
	code, _, door, _, ok := m.PairOn(time.Minute, "", "")
	if !ok {
		t.Fatal("no door")
	}
	if want := []string{"192.168.0.5:7443", "10.0.0.9:7443"}; !slices.Equal(door.Also, want) {
		t.Fatalf("also %v, want %v", door.Also, want)
	}
	link := WebLink(door, code)
	if !strings.HasPrefix(link, "https://studio.local:7443/#pair=") || !strings.Contains(link, "&a=192.168.0.5%3A7443&a=10.0.0.9%3A7443") ||
		strings.Contains(link, "100.64.0.2") {
		t.Fatalf("link %s", link)
	}
	if !slices.Contains(demanded, "10.0.0.9") || !slices.Contains(demanded, "172.16.0.1") {
		t.Fatalf("the doors of the other hosts were not in demand while they opened: %v", demanded)
	}
	// the code redeems through a door the link names, not through another
	if _, _, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: "a", Kind: "mac", Door: "172.16.0.1"}); err == nil {
		t.Fatal("redeemed through a door the link does not name")
	}
	if _, _, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: "a", Kind: "mac", Door: "10.0.0.9"}); err != nil {
		t.Fatalf("redeemed through the wired door: %v", err)
	}
}
