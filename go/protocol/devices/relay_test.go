package devices

import (
	"errors"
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

// Asking for a place leaves an event only when the device was registered, and why it got none is what the device is answered.
func TestAskingForAPlaceOnTheRelayLeavesAnEventOnlyOnceRegistered(t *testing.T) {
	m := New(NewMemStore())
	code, _, _ := m.Pair(time.Minute)
	_, d, err := m.Redeem(code, "a", "mac", "n1", "")
	if err != nil {
		t.Fatal(err)
	}
	var place map[string]any
	var fail error
	m.Relay = &Relay{Enroll: func(Device, string, bool) (map[string]any, error) { return place, fail }}
	s := rpc.NewServer(nil, "", 0, "network", t.Logf)
	events := 0
	s.Event = func(int64, string, string, string) error { events++; return nil }
	Register(s, m, nil)
	ask := func() error {
		_, err := s.Dispatch(rpc.Caller{Kind: "device", Role: "member", Info: map[string]any{"device": d.ID}}, "t", "", "device.relay",
			map[string]any{"enc_pub": "PUB", "request_id": "r"})
		return err
	}
	for _, c := range []struct {
		place  map[string]any
		events int
	}{{nil, 0}, {map[string]any{"device": "acct"}, 0}, {map[string]any{"device": "acct", "key": "K"}, 1}} {
		place = c.place
		if err := ask(); err != nil || events != c.events {
			t.Fatalf("answered %v: %d events, %v", c.place, events, err)
		}
	}
	fail = errors.New("down")
	if e := (*rpc.Error)(nil); !errors.As(ask(), &e) || e.Message != "down" || events != 1 {
		t.Fatalf("answered %v, %d events", e, events)
	}
}
