package devices

import (
	"errors"
	"testing"

	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// The memory store keeps a push token as the database does: on a paired device, replaced by the next, and refused for one not paired.
func TestTheMemStoreKeepsAPushTokenOnAPairedDeviceOnly(t *testing.T) {
	s := NewMemStore()
	m := New(s)
	code, _, _ := m.Pair(DefaultTTL)
	token, d, err := m.Redeem(code, "phone", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if found, err := m.SetPush(d.ID, Push{Platform: "apns", Token: "old", Sandbox: true}); !found || err != nil {
		t.Fatal(found, err)
	}
	if found, err := m.SetPush(d.ID, Push{Platform: "fcm", Token: "new"}); !found || err != nil {
		t.Fatal(found, err)
	}
	if got, _, _ := s.ByTokenHash(hashOf(token)); got.Push == nil || *got.Push != (Push{Platform: "fcm", Token: "new"}) {
		t.Fatalf("the newest token replaces the one before: %+v", got.Push)
	}
	if found, err := m.SetPush("dev_gone", Push{Platform: "fcm", Token: "x"}); found || err != nil {
		t.Fatal("a device that is not paired keeps no token", found, err)
	}
}

// A device revoked while its connection is open has no row: its push token is not_found, not accepted.
func TestAPushTokenFromADeviceNotPairedIsNotFound(t *testing.T) {
	s := rpc.NewServer(nil, "x", store.LatestVersion(), "local", func(string, ...any) {})
	Register(s, New(NewMemStore()), nil)
	var call func(*rpc.Conn, map[string]any) (any, error)
	s.Wrap("device.push_token", func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
		call = next
		return next
	})
	c := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "device", Info: map[string]any{"kind": "device", "device": "dev_gone"}}}
	_, err := call(c, map[string]any{"platform": "fcm", "token": "x"})
	var e *rpc.Error
	if !errors.As(err, &e) || e.Code != "not_found" {
		t.Fatalf("got %v", err)
	}
}

// A token Apple or Google no longer takes is dropped, but only while it is still the device's: one the device gave since stays.
func TestTheMemStoreDropsAPushTokenOnlyWhileItIsTheDevices(t *testing.T) {
	s := NewMemStore()
	m := New(s)
	code, _, _ := m.Pair(DefaultTTL)
	token, d, err := m.Redeem(code, "phone", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	pushOf := func() *Push {
		got, _, _ := s.ByTokenHash(hashOf(token))
		return got.Push
	}
	if found, err := m.SetPush(d.ID, Push{Platform: "apns", Token: "new", Sandbox: true}); !found || err != nil {
		t.Fatal(found, err)
	}
	if err := s.DropPush(d.ID, "old"); err != nil || pushOf() == nil {
		t.Fatalf("a stale token's drop took the newer one: %v %+v", err, pushOf())
	}
	if err := s.DropPush(d.ID, "new"); err != nil || pushOf() != nil {
		t.Fatalf("the token is still kept: %v %+v", err, pushOf())
	}
}

// A code the daemon does not hold is refused in words a person reads.
func TestADeadCodeSaysSo(t *testing.T) {
	m := New(NewMemStore())
	_, _, err := m.Redeem("NOT-A-CODE", "p", "", "", "h")
	var e *rpc.Error
	if !errors.As(err, &e) || e.Message != NoLongerValid {
		t.Fatal(err)
	}
}
