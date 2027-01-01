package reads

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestNodeStatusListsThisMachineFirstAsMasterSelfAndOnlineThenEveryMachine(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	id, err := db.NodeID(e.Home, e.DB)
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_a', 'p1', 'box', 'ha', 1), ('dev_b', 'p1', 'run', 'hb', 1), "+
		"('dev_c', 'p1', 'off', 'hc', 1), ('dev_m', 'p1', 'mac', 'hm', 1)")
	run(t, e, "INSERT INTO nodes(id, person, joined_at, device) VALUES('aaaa', 1, 50, 'dev_a')") // sorts first by id, joined first
	run(t, e, "INSERT INTO nodes(id, person, joined_at, door, door_fp, device) VALUES('bbbb', 1, 60, '10.0.0.2:7777', 'ab', 'dev_b')")
	run(t, e, "INSERT INTO nodes(id, person, joined_at, device) VALUES('cccc', 1, 70, 'dev_c')")
	if err := db.KeepOwnNode(e.DB, id, 100); err != nil {
		t.Fatal(err)
	}
	run(t, e, "UPDATE nodes SET device = 'dev_m' WHERE id = ?", id)
	run(t, e, "INSERT INTO workspaces(name, folder, created_at, machine) VALUES('home', '/a', 1, ?), ('also', '/b', 1, ?), ('lent', '/c', 1, 'bbbb')", id, id)
	v, err := e.nodeStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	none := func(dev string) string {
		return `"device":"` + dev + `","cpu_limit_pct":90,"cellular_limit":true,"own_tasks":"when_full","relayed":false,"metered":null,"cpu_hour_pct":null,"mem_pct":null,"battery":null,"version":null,"cpu_pct":null,"cores":null,"ram_total":null,"agents":null,"update_to":null,"updating":null,"app":null,"shared":false,"unshared_sessions":[]`
	}
	self := `"device":"dev_m","cpu_limit_pct":90,"cellular_limit":true,"own_tasks":"when_full","relayed":false,"metered":null,"cpu_hour_pct":null,"mem_pct":null,"battery":null,"version":null,"cpu_pct":null,"cores":null,"ram_total":null,"agents":null,"update_to":null,"updating":null,"app":null,"shared":false,"unshared_sessions":[]`
	want := `{"cluster":{"machines":4,"name":""},"newest":"","master":{"id":"` + id + `","number":1},"nodes":[` +
		`{"id":"` + id + `","person":"p1","name":"mac","joined_at":"1970-01-01T00:01:40Z","last_seen":"1970-01-01T00:01:40Z","master_number":1,"master":true,"self":true,"online":true,"on":true,"blockers":[],"workspaces":2,"door":null,` + self + `},` +
		`{"id":"aaaa","person":"p1","name":"box","joined_at":"1970-01-01T00:00:50Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":true,"blockers":[],"workspaces":0,"door":null,` + none("dev_a") + `},` +
		`{"id":"bbbb","person":"p1","name":"run","joined_at":"1970-01-01T00:01:00Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":true,"blockers":[],"workspaces":1,"door":{"addr":"10.0.0.2:7777","fp":"ab"},` + none("dev_b") + `},` +
		`{"id":"cccc","person":"p1","name":"off","joined_at":"1970-01-01T00:01:10Z","last_seen":null,"master_number":1,"master":false,"self":false,"online":false,"on":true,"blockers":[],"workspaces":0,"door":null,` + none("dev_c") + `}]}`
	if !sameJSON(string(b), want) {
		t.Fatalf("%s", b)
	}
	mem := 93
	e.Node = func(node string) NodeFacts {
		if node != "bbbb" {
			return NodeFacts{Online: node == id, Version: version.Sha}
		}
		return NodeFacts{Version: "older1", App: &NodeApp{Version: "0.1.16", Ready: "0.1.17"}, Mem: &mem}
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
	for _, want := range []string{`"app":{"version":"0.1.16","ready":"0.1.17"}`, `"mem_pct":93`} {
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
	run(t, e, "INSERT INTO nodes(id, person, joined_at) VALUES('bbbb', 1, 60), ('cccc', 2, 70)")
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
	run(t, e, "INSERT INTO nodes(id, person, joined_at) VALUES('bbbb', 1, 60)")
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

// node.status lists, on a machine, the sessions its Share no longer allows, and none on the master's own row.
func TestNodeStatusListsTheUnsharedSessionsOfAMachine(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_a', 'p1', 'box', 'ha', 1)")
	run(t, e, "INSERT INTO nodes(id, person, joined_at, device) VALUES('aaaa', 1, 50, 'dev_a')")
	if _, err := db.NodeID(e.Home, e.DB); err != nil {
		t.Fatal(err)
	}
	e.NodeUnshared = func(node string) []any {
		return []any{map[string]any{"agent": "a1", "person": "p2", "task": int64(3), "since": int64(5)}}
	}
	v, err := e.nodeStatus(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range v.(map[string]any)["nodes"].([]any) {
		row := n.(map[string]any)
		got := row["unshared_sessions"].([]any)
		if self := row["self"].(bool); self != (len(got) == 0) {
			t.Fatalf("%v: %v", row["id"], got)
		}
	}
}

// node.status says on every row whether that machine's Share is in force, to a member too: set to share and approved by an owner.
func TestNodeStatusSaysToAMemberWhichMachinesAreShared(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO nodes(id, person, joined_at, share) VALUES('waits', 1, 50, 'team'), ('approved', 1, 60, 'team'), ('off', 1, 70, 'off')")
	for node, state := range map[string]string{"waits": owners.ShareWaiting, "approved": owners.ShareApproved, "off": owners.ShareApproved} {
		if _, err := owners.KeepShare(protected.New(e.Home), node, owners.ShareRecord{Person: "p1", State: state, By: "p1", At: 1}); err != nil {
			t.Fatal(err)
		}
	}
	v, err := e.nodeStatus(&rpc.Conn{Caller: rpc.Caller{Role: "member"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, n := range v.(map[string]any)["nodes"].([]any) {
		row := n.(map[string]any)
		got[row["id"].(string)] = row["shared"]
	}
	for node, want := range map[string]bool{"waits": false, "approved": true, "off": false} {
		if got[node] != want {
			t.Errorf("%s: shared %v, want %v", node, got[node], want)
		}
	}
}

func TestNodeReportsOnlyKnownCLIInstallCapabilities(t *testing.T) {
	const mine = true
	row := map[string]any{}
	(NodeFacts{}).on(row, mine)
	if _, ok := row["cli_installs"]; ok {
		t.Fatal("an unknown capability was reported")
	}
	(NodeFacts{CLIInstalls: map[string]bool{"claude": true}}).on(row, mine)
	if got, ok := row["cli_installs"].(map[string]bool); !ok || !got["claude"] {
		t.Fatalf("capability %v", row)
	}
}
