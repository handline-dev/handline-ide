package reads

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/rpc"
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
		return `"device":"` + dev + `","cpu_limit_pct":null,"cpu_hour_pct":null,"mem_pct":null,"battery":null,"version":null,"cpu_pct":null,"cores":null,"ram_total":null,"agents":null,"update_to":null,"app":null,"updating":false,"move_offer":false`
	}
	self := `"device":"dev_m","cpu_limit_pct":null,"cpu_hour_pct":null,"mem_pct":null,"battery":null,"version":null,"cpu_pct":null,"cores":null,"ram_total":null,"agents":null,"update_to":null,"app":null,"updating":false,"move_offer":false`
	want := `{"cluster":{"machines":4,"name":""},"newest":"","update":null,"master":{"id":"` + id + `","number":1},"nodes":[` +
		`{"id":"` + id + `","person":"p1","name":"mac","joined_at":"1970-01-01T00:01:40Z","last_seen":"1970-01-01T00:01:40Z","master_number":1,"master":true,"self":true,"online":true,"on":true,"blockers":[],"door":null,` + self + `},` +
		`{"id":"aaaa","person":"p1","name":"box","joined_at":"1970-01-01T00:00:50Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":false,"blockers":[],"door":null,` + none("dev_a") + `},` +
		`{"id":"bbbb","person":"p1","name":"run","joined_at":"1970-01-01T00:01:00Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":true,"blockers":[],"door":{"addr":"10.0.0.2:7777","fp":"ab"},` + none("dev_b") + `},` +
		`{"id":"cccc","person":"p1","name":"off","joined_at":"1970-01-01T00:01:10Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":false,"blockers":[],"door":null,` + none("dev_c") + `}]}`
	if !sameJSON(string(b), want) {
		t.Fatalf("%s", b)
	}
	mem := 93
	e.Node = func(node string) NodeFacts {
		if node != "bbbb" {
			return NodeFacts{Online: node == id, Version: version.Sha}
		}
		return NodeFacts{Version: "older1", App: &NodeApp{Version: "0.1.16", Ready: "0.1.17"}, Mem: &mem, Updating: true}
	}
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
	if json.Unmarshal(b, &got) != nil || len(got.Nodes) != 4 || got.Nodes[1].Version == nil || *got.Nodes[1].Version != version.Sha || got.Nodes[2].Version == nil || *got.Nodes[2].Version != "older1" {
		t.Fatalf("a runner's version is its heartbeat's: %s", b)
	}
	for _, want := range []string{`"app":{"version":"0.1.16","ready":"0.1.17"}`, `"mem_pct":93`, `"updating":true`} {
		if strings.Count(string(b), want) != 1 {
			t.Fatalf("a machine's facts are its own row's, want one %s: %s", want, b)
		}
	}
}

// What runs on a machine and how hard is told to the owner and to the machine's own person; another member reads the rest of its row.
func TestAMembersNodeStatusHidesTheLoadOfAnothersMachine(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)")
	run(t, e, "INSERT INTO nodes(id, person, joined_at, working) VALUES('bbbb', 1, 60, 1), ('cccc', 2, 70, 1)")
	cpu := 12
	e.Node = func(string) NodeFacts {
		return NodeFacts{Online: true, Version: "v1", CPU: &cpu, Cores: 8, RAMTotal: 1 << 30, UpdateTo: "v2",
			Agents: &NodeAgents{Working: 1, Total: 1, Keys: []string{"amy"}}}
	}
	for _, c := range []struct {
		name  string
		conn  *rpc.Conn
		sees  []string
		blind []string
	}{
		{"the owner", asFounder, []string{"bbbb", "cccc"}, nil},
		{"a member", asPerson("p2", "member"), []string{"cccc"}, []string{"bbbb"}},
		{"an agent", &rpc.Conn{Caller: rpc.Caller{Role: "agent", Kind: "agent", Key: "a-1"}}, nil, []string{"bbbb", "cccc"}},
	} {
		v, err := e.nodeStatus(c.conn, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range v.(map[string]any)["nodes"].([]any) {
			row := n.(map[string]any)
			if row["version"] != "v1" || row["update_to"] != "v2" {
				t.Errorf("%s reads every machine's version: %v", c.name, row)
			}
			for _, fact := range []string{"cpu_pct", "cores", "ram_total", "agents"} {
				id := row["id"].(string)
				if slices.Contains(c.sees, id) && row[fact] == nil || slices.Contains(c.blind, id) && row[fact] != nil {
					t.Errorf("%s reads %s of %s as %v", c.name, fact, id, row[fact])
				}
			}
		}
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

// A machine at or over its CPU limit for half the hour offers its projects a move while another machine that takes one is not.
func TestTheMoveOfferNeedsAFullMachineAndAnotherWithRoom(t *testing.T) {
	t.Parallel()
	full := offerMachine{id: "mini", takes: true, full: true}
	for _, c := range []struct {
		name  string
		other offerMachine
		want  bool
	}{
		{"another with room", offerMachine{id: "air", takes: true}, true},
		{"another full too", offerMachine{id: "air", takes: true, full: true}, false},
		{"another that takes none", offerMachine{id: "air"}, false},
	} {
		got := moveOffers([]offerMachine{full, c.other})
		if got["mini"] != c.want || got["air"] {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if got := moveOffers([]offerMachine{{id: "mini", takes: true}, {id: "air", takes: true}}); len(got) != 0 {
		t.Errorf("no machine full: %v", got)
	}
}

// node.status marks a machine's row with the offer only while the setting is on, reading its minutes at or over its own limit, and only
// while the other machine is On, online and on the master's version.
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
	var asked float64
	offline, otherVersion := false, false
	e.Node = func(node string) NodeFacts {
		return NodeFacts{Online: node == id || !offline, OtherVersion: node != id && otherVersion, MinutesOver: func(pct float64) int {
			if node == id {
				asked = pct
				return 30
			}
			return 60
		}}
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
	none := func(why string) {
		t.Helper()
		if b := offered(); strings.Contains(b, `"move_offer":true`) {
			t.Errorf("offered with the other machine %s: %s", why, b)
		}
	}
	otherVersion = true
	none("on another version")
	otherVersion, offline = false, true
	none("offline")
	offline = false
	run(t, e, "UPDATE nodes SET working = 0 WHERE id = 'bbbb'")
	none("set to Off")
}
