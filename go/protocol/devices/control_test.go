package devices

import (
	"crypto/hpke"
	"encoding/base64"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// controlRig is a cluster of five machines: the main computer and another Mac of the first owner (p1), a second owner's (p2), a
// member's (p3), and one paired before people had keys, which is the first owner's. Agents a1, a2 and a3 work for p1, p2 and p3.
func controlRig(t *testing.T) (*Manager, *rpc.Server) {
	t.Helper()
	store := NewMemStore()
	for _, d := range []Device{
		{ID: "main", Name: "Main", Person: "p1", Node: "n_main"}, {ID: "o1", Name: "O1", Person: "p1", Node: "n_o1"},
		{ID: "o2", Name: "O2", Person: "p2", Node: "n_o2"}, {ID: "m3", Name: "M3", Person: "p3", Node: "n_m3"},
		{ID: "old", Name: "Old", Node: "n_old"},
	} {
		if err := store.Add(d, "h_"+d.ID); err != nil {
			t.Fatal(err)
		}
	}
	m := New(store)
	m.Self = "n_main"
	m.FirstOwner = func() string { return "p1" }
	m.WorksFor = func(agent string) (string, bool, error) {
		person := "p" + strings.TrimPrefix(agent, "a")
		return person, person != "p3", nil
	}
	m.Update = func(string) error { return nil }
	m.MakeMaster = func(id string, _ bool) error {
		if id == "main" {
			return rpc.Refused("it is the main computer already", "node", "")
		}
		return nil
	}
	s := rpc.NewServer(nil, "", 0, "network", t.Logf)
	Register(s, m, nil)
	return m, s
}

// callers are who asks: the first owner at the app, a second owner's and a member's phone, and the agents of each.
var callers = map[string]rpc.Caller{
	"first owner":     {Kind: "person", Key: "p1", Role: "owner"},
	"second owner":    {Kind: "device", Key: "p2", Person: "p2", Role: "owner", Info: map[string]any{"device": "phone2"}},
	"member":          {Kind: "device", Key: "p3", Person: "p3", Role: "member", Info: map[string]any{"device": "phone3"}},
	"agent of first":  {Kind: "agent", Key: "a1", Role: "agent"},
	"agent of second": {Kind: "agent", Key: "a2", Role: "agent"},
	"agent of member": {Kind: "agent", Key: "a3", Role: "agent"},
}

// mayOf is what each caller may use on each device: its own person's devices are theirs and their agents' within the method's role,
// an old device is the first owner's, and an owner removes any device but the main.
var mayOf = map[string]map[string][]string{
	"first owner": {"main": {Update, Switch, Rename}, "o1": {Update, Switch, Rename, MakeMain, Remove}, "o2": {Remove}, "m3": {Remove},
		"old": {Update, Switch, Rename, MakeMain, Remove}},
	"second owner":    {"main": {}, "o1": {Remove}, "o2": {Update, Switch, Rename, MakeMain, Remove}, "m3": {Remove}, "old": {Remove}},
	"member":          {"main": {}, "o1": {}, "o2": {}, "m3": {Update, Switch, Remove}, "old": {}},
	"agent of first":  {"main": {Update, Switch}, "o1": {Update, Switch}, "o2": {}, "m3": {}, "old": {Update, Switch}},
	"agent of second": {"main": {}, "o1": {}, "o2": {Update, Switch}, "m3": {}, "old": {}},
	"agent of member": {"main": {}, "o1": {}, "o2": {}, "m3": {Update, Switch}, "old": {}},
}

// call runs method's handler itself as c, with no database to keep its reply in.
func call(s *rpc.Server, method string, c rpc.Caller, p map[string]any) (any, error) {
	var h func(*rpc.Conn, map[string]any) (any, error)
	s.Wrap(method, func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
		h = next
		return next
	})
	return h(&rpc.Conn{Caller: c}, p)
}

// devices.list gives each caller the controls it may use on each device it sees.
func TestEachDeviceRowSaysTheControlsItsCallerMayUse(t *testing.T) {
	_, s := controlRig(t)
	for who, c := range callers {
		res, err := call(s, "devices.list", c, map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range res.(map[string]any)["devices"].([]map[string]any) {
			want, seen := mayOf[who][row["id"].(string)]
			if seen && !reflect.DeepEqual(row["may"], want) {
				t.Errorf("%s on %s: may %v, want %v", who, row["id"], row["may"], want)
			}
		}
	}
}

func TestCLIActionNodeIDsKeepDevicePermissions(t *testing.T) {
	m, s := controlRig(t)
	if err := m.store.(*MemStore).Add(Device{ID: "other", Name: "n_o1", Person: "p1", Node: "n_other"}, "hash"); err != nil {
		t.Fatal(err)
	}
	m.NodeDevice = func(node string) (string, error) {
		if node == "n_o1" {
			return "o1", nil
		}
		if node == "n_o2" {
			return "o2", nil
		}
		return "", nil
	}
	m.CLIUpdate = func(d Device, vendor string) (map[string]any, error) {
		return map[string]any{"device": d.ID, "vendor": vendor}, nil
	}
	got, err := call(s, "device.cli_update", callers["first owner"], map[string]any{"device": "n_o1", "vendor": "claude"})
	if err != nil || got.(map[string]any)["device"] != "o1" {
		t.Fatalf("own node: %v %v", got, err)
	}
	if _, err = call(s, "device.cli_update", callers["first owner"], map[string]any{"device": "n_o2", "vendor": "claude"}); err == nil {
		t.Fatal("another person's device was readable")
	}
	sentinel := errors.New("observed")
	for _, method := range []string{"device.update_cli", "device.install_cli"} {
		var target string
		start := func(d Device, _, _, _ string) (map[string]any, error) { target = d.ID; return nil, sentinel }
		m.UpdateCLI, m.InstallCLI = start, start
		_, err := call(s, method, callers["first owner"], map[string]any{"device": "n_o1", "vendor": "claude"})
		if !errors.Is(err, sentinel) || target != "o1" {
			t.Fatalf("%s target %q: %v", method, target, err)
		}
	}
}

// Every write goes through exactly when the row says so: device.update, device.rename, device.make_master, device.revoke and a machine's
// switch, for each caller on each device.
func TestEachWriteFollowsTheControlsTheRowGives(t *testing.T) {
	writes := map[string]func(m *Manager, s *rpc.Server, c rpc.Caller, id string) error{
		Update: func(_ *Manager, s *rpc.Server, c rpc.Caller, id string) error {
			_, err := call(s, "device.update", c, map[string]any{"device": id})
			return err
		},
		Rename: func(_ *Manager, s *rpc.Server, c rpc.Caller, id string) error {
			_, err := call(s, "device.rename", c, map[string]any{"device": id, "name": "New " + id})
			return err
		},
		MakeMain: func(_ *Manager, s *rpc.Server, c rpc.Caller, id string) error {
			_, err := call(s, "device.make_master", c, map[string]any{"device": id})
			return err
		},
		Remove: func(_ *Manager, s *rpc.Server, c rpc.Caller, id string) error {
			_, err := call(s, "device.revoke", c, map[string]any{"device": id})
			return err
		},
		Switch: func(m *Manager, _ *rpc.Server, c rpc.Caller, id string) error {
			a, err := m.AskerOf(&rpc.Conn{Caller: c})
			if err != nil {
				return err
			}
			off := false
			return m.SetMachine("n_"+id, a, NodeSet{CellularLimit: &off}, nil, nil)
		},
	}
	for who, c := range callers {
		for id, may := range mayOf[who] {
			for control, write := range writes {
				m, s := controlRig(t)
				err := write(m, s, c, id)
				if slices.Contains(may, control) != (err == nil) {
					t.Errorf("%s, %s on %s: %v", who, control, id, err)
				}
			}
		}
	}
}

// A revoke of a device that is not there is settled, removed: the end it asks for already holds.
func TestRevokeOfAGoneDeviceIsSettledNotNotFound(t *testing.T) {
	_, s := controlRig(t)
	for _, c := range callers {
		_, err := call(s, "device.revoke", c, map[string]any{"device": "no-such-device"})
		var e *rpc.Error
		if !errors.As(err, &e) || e.Data["gate"] != "settled" || e.Data["settled"].(map[string]any)["same"] != true {
			t.Fatalf("%v", err)
		}
	}
}

// device.push_token keeps the hybrid key a phone gives with its token, and refuses one that is no X-Wing public key.
func TestPushTokenKeepsAHybridKeyAndRefusesABadOne(t *testing.T) {
	m, s := controlRig(t)
	phone := rpc.Caller{Kind: "device", Key: "p1", Person: "p1", Role: "owner", Info: map[string]any{"device": "main"}}
	priv, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	good := base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes())
	if _, err := call(s, "device.push_token", phone, map[string]any{"platform": "apns", "token": "t", "seal_pub": good}); err != nil {
		t.Fatal(err)
	}
	if d, _, _ := m.store.ByTokenHash("h_main"); d.Push == nil || d.Push.SealPub != good {
		t.Fatalf("kept %+v", d.Push)
	}
	if _, err := call(s, "device.push_token", phone, map[string]any{"platform": "apns", "token": "t", "seal_pub": "AAAA"}); err == nil {
		t.Fatal("a bad key was taken")
	}
}

// Moving the main computer and turning its Share off takes its own person too.
func TestOnlyTheMainComputersPersonStopsItSharingAsItMoves(t *testing.T) {
	_, s := controlRig(t)
	move := map[string]any{"device": "o2", "stop_sharing": true}
	if _, err := call(s, "device.make_master", callers["second owner"], move); err == nil || !strings.Contains(err.Error(), "stops sharing it") {
		t.Fatalf("another owner stopped the main computer sharing: %v", err)
	}
	delete(move, "stop_sharing")
	if _, err := call(s, "device.make_master", callers["second owner"], move); err != nil {
		t.Fatal(err)
	}
}
