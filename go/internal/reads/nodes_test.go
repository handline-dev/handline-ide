package reads

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/version"
)

func TestNodeStatusListsThisMachineFirstAsMasterSelfAndOnlineThenEveryMachineOnOrOff(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	id, err := db.NodeID(e.Home, e.DB)
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_a', 'p1', 'box', 'ha', 1), ('dev_b', 'p1', 'run', 'hb', 1), "+
		"('dev_c', 'p1', 'off', 'hc', 1), ('dev_m', 'p1', 'mac', 'hm', 1)")
	run(t, e, "INSERT INTO nodes(id, person, joined_at, working, device) VALUES('aaaa', 1, 50, 0, 'dev_a')") // sorts first by id, joined first
	run(t, e, "INSERT INTO nodes(id, person, joined_at, working, door, door_fp, device) VALUES('bbbb', 1, 60, 1, '10.0.0.2:7777', 'ab', 'dev_b')")
	run(t, e, "INSERT INTO nodes(id, person, joined_at, working, device) VALUES('cccc', 1, 70, 0, 'dev_c')")
	if err := db.KeepOwnNode(e.DB, id, 100); err != nil {
		t.Fatal(err)
	}
	run(t, e, "UPDATE nodes SET device = 'dev_m' WHERE id = '"+id+"'")
	v, err := e.nodeStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	none := func(dev string) string {
		return `"device":"` + dev + `","cpu_limit_pct":null,"cpu_hour_pct":null,"mem_pct":null,"battery":null,"set_aside":null,"put_back":null,"version":null,"app":null,"updating":false,"update_pct":null,"move_offer":false`
	}
	self := `"device":null,"cpu_limit_pct":null,"cpu_hour_pct":null,"mem_pct":null,"battery":null,"set_aside":null,"put_back":null,"version":"` + version.Sha + `","app":null,"updating":false,"update_pct":null,"move_offer":false`
	want := `{"cluster":{"machines":4,"name":""},"newest":"","update":null,"master":{"id":"` + id + `","number":1},"nodes":[` +
		`{"id":"` + id + `","person":"p1","name":"mac","joined_at":"1970-01-01T00:01:40Z","last_seen":"1970-01-01T00:01:40Z","master_number":1,"master":true,"self":true,"online":true,"on":true,"blockers":[],"door":null,` + self + `},` +
		`{"id":"aaaa","person":"p1","name":"box","joined_at":"1970-01-01T00:00:50Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":false,"blockers":[],"door":null,` + none("dev_a") + `},` +
		`{"id":"bbbb","person":"p1","name":"run","joined_at":"1970-01-01T00:01:00Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":true,"blockers":[],"door":{"addr":"10.0.0.2:7777","fp":"ab"},` + none("dev_b") + `},` +
		`{"id":"cccc","person":"p1","name":"off","joined_at":"1970-01-01T00:01:10Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":false,"blockers":[],"door":null,` + none("dev_c") + `}]}`
	if !sameJSON(string(b), want) {
		t.Fatalf("%s", b)
	}
	e.NodeHeard = func(node string) (bool, string, bool) { return false, "older1", node == "bbbb" }
	v, err = e.nodeStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(v)
	var got struct {
		Nodes []struct {
			Version *string `json:"version"`
		} `json:"nodes"`
	}
	if json.Unmarshal(b, &got) != nil || len(got.Nodes) != 4 || got.Nodes[1].Version != nil || got.Nodes[2].Version == nil || *got.Nodes[2].Version != "older1" {
		t.Fatalf("a runner's version is its heartbeat's: %s", b)
	}
	e.NodeApp = func(node string) any {
		if node != "bbbb" {
			return nil
		}
		return map[string]any{"version": "0.1.16", "ready": "0.1.17"}
	}
	v, _ = e.nodeStatus(nil, nil)
	b, _ = json.Marshal(v)
	if !strings.Contains(string(b), `"app":{"ready":"0.1.17","version":"0.1.16"}`) {
		t.Fatalf("a runner's Mac app is its heartbeat's: %s", b)
	}
	pct := 40
	e.NodeUpdatePct = func(string) *int { return &pct }
	e.NodeUpdating = func(node string) bool { return node == "bbbb" }
	v, _ = e.nodeStatus(nil, nil)
	b, _ = json.Marshal(v)
	if strings.Count(string(b), `"update_pct":40`) != 1 || strings.Count(string(b), `"update_pct":null`) != 3 {
		t.Fatalf("only a machine a cluster update waits for says its download: %s", b)
	}
	e.NodeUpdatePct, e.NodeUpdating = nil, nil
	e.NodeMem = func(node string) *int {
		if node != "bbbb" {
			return nil
		}
		pct := 93
		return &pct
	}
	v, _ = e.nodeStatus(nil, nil)
	b, _ = json.Marshal(v)
	if strings.Count(string(b), `"mem_pct":93`) != 1 || strings.Count(string(b), `"mem_pct":null`) != 3 {
		t.Fatalf("a machine's memory in use is its own row's: %s", b)
	}
}

// A machine's row carries what went back from its newest board put back: when, the count of each kind and the tasks it became; a refused
// item and an older board's items are not counted.
func TestNodeStatusSaysWhatWentBackFromAMachinesBoard(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO nodes(id, person, joined_at, working) VALUES('bbbb', 1, 60, 0), ('bbbbb', 1, 60, 0)")
	run(t, e, "INSERT INTO put_back(board, kind, aside_id, new_id, at) VALUES"+
		"('bbbb:db.set-aside-1.sqlite', 'task', 1, 11, 100), ('bbbb:db.set-aside-1.sqlite', 'comment', 2, 30, 100),"+
		"('bbbb:db.set-aside-2.sqlite', 'task', 5, 14, 200), ('bbbb:db.set-aside-2.sqlite', 'task', 4, 13, 200),"+
		"('bbbb:db.set-aside-2.sqlite', 'comment', 6, 31, 200), ('bbbb:db.set-aside-2.sqlite', 'comment', 7, 0, 200),"+
		"('bbbb:db.set-aside-2.sqlite', 'done', 3, 32, 210), ('bbbb:db.set-aside-2.sqlite', 'say', 9, 40, 210)")
	v, err := e.nodeStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	want := `"put_back":{"at":"1970-01-01T00:03:30Z","comments":1,"dones":1,"messages":1,"task_ids":[13,14],"tasks":2}`
	if strings.Count(string(b), want) != 1 || strings.Count(string(b), `"put_back":null`) != 1 {
		t.Fatalf("want bbbb's newest board put back on its row alone: %s", b)
	}
}

// node.status puts each machine's blockers on its row.
func TestNodeStatusGivesEachMachineItsBlockers(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(4, 'shop', '/shop', 1)")
	run(t, e, "INSERT INTO nodes(id, person, joined_at, working) VALUES('bbbb', 1, 60, 0)")
	e.NodeBlockers = func(node string, _ []string) any {
		return []map[string]string{{"kind": "login", "text": node}}
	}
	v, err := e.nodeStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if !strings.Contains(string(b), `"blockers":[{"kind":"login","text":"bbbb"}]`) {
		t.Fatalf("%s", b)
	}
}

// A machine at or over its CPU limit for half the hour offers its projects a move while another machine, On and online, is not.
func TestTheMoveOfferNeedsAFullMachineAndAnotherWithRoom(t *testing.T) {
	t.Parallel()
	full := offerMachine{id: "mini", on: true, online: true, full: true}
	for _, c := range []struct {
		name  string
		other offerMachine
		want  bool
	}{
		{"another with room", offerMachine{id: "air", on: true, online: true}, true},
		{"another full too", offerMachine{id: "air", on: true, online: true, full: true}, false},
		{"another set to Off", offerMachine{id: "air", online: true}, false},
		{"another offline", offerMachine{id: "air", on: true}, false},
	} {
		got := moveOffers([]offerMachine{full, c.other})
		if got["mini"] != c.want || got["air"] {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if got := moveOffers([]offerMachine{{id: "mini", on: true, online: true}, {id: "air", on: true, online: true}}); len(got) != 0 {
		t.Errorf("no machine full: %v", got)
	}
}

// node.status marks a machine's row with the offer only while the setting is on, reading its minutes at or over its own limit.
func TestNodeStatusMarksTheMoveOfferOnlyWhenOn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	id, err := db.NodeID(e.Home, e.DB)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.KeepOwnNode(e.DB, id, 100); err != nil {
		t.Fatal(err)
	}
	run(t, e, "UPDATE nodes SET cpu_limit_pct = 50 WHERE id = ?", id)
	run(t, e, "INSERT INTO nodes(id, person, joined_at, working) VALUES('bbbb', 1, 60, 1)")
	e.NodeOnline = func(string) bool { return true }
	var asked float64
	e.NodeFullMinutes = func(node string, pct float64) int {
		if node == id {
			asked = pct
			return 30
		}
		return 60
	}
	offered := func() string {
		v, err := e.nodeStatus(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	if strings.Contains(offered(), `"move_offer":true`) {
		t.Fatal("offered with the setting off")
	}
	e.MoveOffer = func() bool { return true }
	if b := offered(); strings.Count(b, `"move_offer":true`) != 1 || asked != 50 {
		t.Fatalf("asked at %v: %s", asked, b)
	}
}
