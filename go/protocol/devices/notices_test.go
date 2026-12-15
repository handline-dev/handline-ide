package devices

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// handlerOf is name's handler itself, called with no database to keep its reply in.
func handlerOf(s *rpc.Server, name string) func(device string, p map[string]any) error {
	var h func(*rpc.Conn, map[string]any) (any, error)
	s.Wrap(name, func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
		h = next
		return next
	})
	return func(device string, p map[string]any) error {
		_, err := h(&rpc.Conn{Caller: rpc.Caller{Kind: "device", Role: "member", Info: map[string]any{"device": device}}}, p)
		return err
	}
}

// A phone turns its own switches, the one it names alone, and the list shows them; a caller that is no device, a call that names none
// and a value that is no boolean are refused.
func TestAPhoneTurnsItsOwnNoticeSwitches(t *testing.T) {
	m := New(NewMemStore())
	code, _, _ := m.Pair(time.Minute)
	_, d, err := m.Redeem(code, "phone", "ios", "", "")
	if err != nil {
		t.Fatal(err)
	}
	s := rpc.NewServer(nil, "", 0, "network", t.Logf)
	var told []any
	Register(s, m, func(typ string, data, _ map[string]any, _ string) {
		if typ == "device.changed" {
			told = append(told, data["notices"])
		}
	})
	call := handlerOf(s, "device.notices")
	for _, p := range []map[string]any{{"replies": false}, {"waiting": false}, {"replies": true}} {
		if err := call(d.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	want := []any{map[string]any{"waiting": true, "replies": false}, map[string]any{"waiting": false, "replies": false}, map[string]any{"waiting": false, "replies": true}}
	if !reflect.DeepEqual(told, want) {
		t.Fatalf("%v", told)
	}
	if rows, err := m.List(d.ID, ""); err != nil || !reflect.DeepEqual(rows[0]["notices"], want[2]) {
		t.Fatalf("%v %v", rows, err)
	}
	for name, c := range map[string]struct {
		device, code string
		p            map[string]any
	}{
		"no device":   {"", "refused", map[string]any{"replies": false}},
		"gone":        {"dev_gone", "not_found", map[string]any{"replies": false}},
		"names none":  {d.ID, "bad_request", map[string]any{}},
		"not boolean": {d.ID, "bad_request", map[string]any{"waiting": "no"}},
	} {
		var e *rpc.Error
		if err := call(c.device, c.p); !errors.As(err, &e) || e.Code != c.code {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The key a device names when it pairs, or later when it asks for its place on the relay, is the one kept.
func TestADevicesPublicKeyIsKept(t *testing.T) {
	store := NewMemStore()
	m := New(store)
	code, _, _ := m.Pair(time.Minute)
	_, d, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: "phone", Kind: "ios", EncPub: "K1"})
	if err != nil || d.EncPub != "K1" {
		t.Fatal(d, err)
	}
	s := rpc.NewServer(nil, "", 0, "network", t.Logf)
	Register(s, m, nil)
	if err := handlerOf(s, "device.relay")(d.ID, map[string]any{"enc_pub": "K2"}); err != nil {
		t.Fatal(err)
	}
	if ds, _ := store.List(); ds[0].EncPub != "K2" {
		t.Fatalf("%+v", ds[0])
	}
}
