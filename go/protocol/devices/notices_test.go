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
	return func(device string, p map[string]any) error {
		_, err := call(s, name, rpc.Caller{Kind: "device", Role: "member", Info: map[string]any{"device": device}}, p)
		return err
	}
}

// A phone sets its own notices, whichever it names and no other, and the list shows them; a caller that is no device, a call that names
// none and a value outside what a setting takes are refused. The old switch of what waits is a level.
func TestAPhoneSetsItsOwnNotices(t *testing.T) {
	m := New(NewMemStore())
	code, _ := pair(m, time.Minute)
	_, d, err := redeem(m, code, "phone", "ios", "", "")
	if err != nil {
		t.Fatal(err)
	}
	s := rpc.NewServer(nil, "", 0, "network", t.Logf)
	var told []map[string]any
	Register(s, m, func(typ string, data, _ map[string]any, _ string) {
		if typ == "device.changed" {
			told = append(told, data["notices"].(map[string]any))
		}
	})
	call := func(device string, p map[string]any) (any, error) {
		return call(s, "device.notices", rpc.Caller{Kind: "device", Role: "member", Info: map[string]any{"device": device}}, p)
	}
	level := func() string { return told[len(told)-1]["level"].(string) }
	steps := []struct {
		p     map[string]any
		check func(map[string]any) bool
	}{
		{map[string]any{"replies": false}, func(n map[string]any) bool {
			return n["replies"] == false && n["level"] == LevelNeedsMe && n["waiting"] == true
		}},
		{map[string]any{"waiting": false}, func(n map[string]any) bool { return n["level"] == LevelNothing && n["waiting"] == false }},
		{map[string]any{"waiting": true}, func(n map[string]any) bool { return n["level"] == LevelNeedsMe }},
		{map[string]any{"level": "custom", "kinds": []any{"decide", "done", "decide"}, "waiting": false}, func(n map[string]any) bool {
			return n["level"] == LevelCustom && reflect.DeepEqual(n["kinds"], []string{"decide", "done"})
		}},
		{map[string]any{"every": 45, "quiet_days": []any{float64(6), float64(0)}, "tz": "Asia/Seoul",
			"quiet_hours": map[string]any{"on": true, "from": "22:00", "to": "08:00"}}, func(n map[string]any) bool {
			return n["every"] == 45 && reflect.DeepEqual(n["quiet_days"], []int{0, 6}) && n["tz"] == "Asia/Seoul" && n["level"] == LevelCustom &&
				reflect.DeepEqual(n["quiet_hours"], map[string]any{"on": true, "from": "22:00", "to": "08:00"}) && n["next_at"] != nil
		}},
	}
	for i, st := range steps {
		if _, err := call(d.ID, st.p); err != nil {
			t.Fatal(i, err)
		}
		if !st.check(told[len(told)-1]) {
			t.Fatalf("step %d %v: %v", i, st.p, told[len(told)-1])
		}
	}
	if rows, err := m.List(d.ID, "", nil); err != nil || !reflect.DeepEqual(rows[0]["notices"].(map[string]any)["quiet_days"], []int{0, 6}) || rows[0]["notices"].(map[string]any)["held"] != 0 {
		t.Fatalf("%v %v (%s)", rows, err, level())
	}
	for name, c := range map[string]struct {
		device, code string
		p            map[string]any
	}{
		"no device":     {"", "refused", map[string]any{"replies": false}},
		"gone":          {"dev_gone", "not_found", map[string]any{"replies": false}},
		"names none":    {d.ID, "bad_request", map[string]any{}},
		"not boolean":   {d.ID, "bad_request", map[string]any{"waiting": "no"}},
		"no such level": {d.ID, "bad_request", map[string]any{"level": "some"}},
		"no such kind":  {d.ID, "bad_request", map[string]any{"kinds": []any{"alarm"}}},
		"odd period":    {d.ID, "bad_request", map[string]any{"every": 50}},
		"no such day":   {d.ID, "bad_request", map[string]any{"quiet_days": []any{7.0}}},
		"bad time":      {d.ID, "bad_request", map[string]any{"quiet_hours": map[string]any{"on": true, "from": "25:00", "to": "08:00"}}},
		"bad zone":      {d.ID, "bad_request", map[string]any{"tz": "Mars/Base"}},
	} {
		var e *rpc.Error
		if _, err := call(c.device, c.p); !errors.As(err, &e) || e.Code != c.code {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A phone that holds its notices is told what it holds: the reply of device.notices and the list say how many.
func TestAPhoneSaysHowManyNoticesItHolds(t *testing.T) {
	m := New(NewMemStore())
	code, _ := pair(m, time.Minute)
	_, d, err := redeem(m, code, "phone", "ios", "", "")
	if err != nil {
		t.Fatal(err)
	}
	m.Held = func(Device) (int, error) { return 3, nil }
	every := 60
	got, err := m.SetNotices(d.ID, NoticePatch{Every: &every}, nil, func(string, map[string]any, map[string]any, string) {})
	if err != nil || got["held"] != 3 {
		t.Fatalf("%v %v", got, err)
	}
	if rows, _ := m.List(d.ID, "", nil); rows[0]["notices"].(map[string]any)["held"] != 3 {
		t.Fatalf("%v", rows)
	}
	every = 0
	if got, err = m.SetNotices(d.ID, NoticePatch{Every: &every}, nil, func(string, map[string]any, map[string]any, string) {}); err != nil || got["held"] != 0 {
		t.Fatalf("a phone that holds nothing holds none: %v %v", got, err)
	}
}

// The key a device names when it pairs, or later when it asks for its place on the relay, is the one kept.
func TestADevicesPublicKeyIsKept(t *testing.T) {
	store := NewMemStore()
	m := New(store)
	code, _ := pair(m, time.Minute)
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
