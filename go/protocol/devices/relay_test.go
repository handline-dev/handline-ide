package devices

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// A code made at a door redeems through the relay only when its link carries the relay; elsewhere it stays the door's own.
func TestACodeWhoseLinkCarriesTheRelayRedeemsThroughIt(t *testing.T) {
	m := New(NewMemStore())
	door := Door{Addr: "10.0.0.2:8443", IPs: []string{"10.0.0.2"}}
	signedIn := false
	m.Relay = &Relay{Link: func() (url.Values, bool) { return url.Values{"nk": {"K"}, "tk": {"T"}}, signedIn }}

	plain, _, _ := m.PairAt(time.Minute, door, "")
	if link, relayed := m.relayLink(plain, WebLink(door, plain)); relayed || strings.Contains(link, "nk=") {
		t.Fatalf("a master not signed in put the relay on its link: %s", link)
	}
	if _, _, _, _, err := m.RedeemReplacing(Redeeming{Code: plain, Name: "a", Door: rpc.RelayDoor}); err == nil {
		t.Fatal("a door's code redeemed through the relay")
	}

	signedIn = true
	code, _, _ := m.PairAt(time.Minute, door, "")
	link, relayed := m.relayLink(code, WebLink(door, code))
	if !relayed || !strings.Contains(link, "&nk=K&tk=T") {
		t.Fatalf("link %s", link)
	}
	if _, _, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: "b", Door: rpc.RelayDoor}); err != nil {
		t.Fatalf("through the relay: %v", err)
	}
}

func TestEnrollIsAskedOnlyWithAKeyAndARelay(t *testing.T) {
	m := New(NewMemStore())
	if r, err := m.enroll(Device{ID: "d"}, "PUB", renewKey); r != nil || err != nil {
		t.Fatal("enrolled with no relay")
	}
	var got []string
	m.Relay = &Relay{Enroll: func(d Device, pub string, renew bool) (map[string]any, error) {
		got = append(got, d.ID+" "+pub)
		return map[string]any{"device": "acct"}, nil
	}}
	if r, _ := m.enroll(Device{ID: "d"}, "", renewKey); r != nil {
		t.Fatal("enrolled a device that sent no key")
	}
	if r, _ := m.enroll(Device{ID: "d"}, "PUB", keepKey); r["device"] != "acct" || len(got) != 1 || got[0] != "d PUB" {
		t.Fatalf("%v %v", r, got)
	}
}
