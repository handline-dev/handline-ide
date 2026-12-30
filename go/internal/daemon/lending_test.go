package daemon

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/devices"
)

// joinAs trades a code for a token as a machine joining: kind and node as hl device join gives them.
func joinAs(t *testing.T, d *Daemon, code, name, kind, node string) map[string]any {
	t.Helper()
	return dialNet(t, d).ask(`{"jsonrpc":"2.0","id":1,"method":"device.redeem","params":{"code":"` + code + `","name":"` + name +
		`","kind":"` + kind + `","node":"` + node + `","request_id":"r-` + name + `"}}`)
}

// machines is node.status' machines that joined (the master's own left out) as their person and switch.
func machines(t *testing.T, c *wsClient) map[string]string {
	t.Helper()
	r := c.ask(`{"jsonrpc":"2.0","id":5,"method":"node.status","params":{}}`)["result"].(map[string]any)
	out := map[string]string{}
	for _, n := range r["nodes"].([]any)[1:] { // the first is the master's own
		row := n.(map[string]any)
		out[row["id"].(string)] = fmt.Sprintf("%s %v", row["person"], row["on"])
	}
	return out
}

// The switch's two values, for set.
const (
	switchOn  = true
	switchOff = false
)

func set(c *wsClient, node string, on bool) map[string]any {
	return c.ask(fmt.Sprintf(`{"jsonrpc":"2.0","id":6,"method":"setting.set","params":{"key":"on","device":"%s","value":%v,"request_id":"set-%s-%v"}}`,
		node, on, node, on))
}

func startsHeld(c *wsClient) any {
	return c.ask(`{"jsonrpc":"2.0","id":7,"method":"daemon.status","params":{}}`)["result"].(map[string]any)["starts_held"]
}

func TestAJoinedMachineIsItsPersonsDeviceOnAndOnlyTheySwitchOrTakeItBack(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	if _, err := d.db.Exec("INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	if err := owners.Keep(protected.New(d.cfg.Home), "p2", "owner"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	r := joinAs(t, d, code, "box", "server", "n-box")
	box, _ := r["result"].(map[string]any)
	if box == nil {
		t.Fatalf("redeem: %v", r)
	}
	miaCode, _, _, _, _ := d.dev.PairOn(time.Minute, "", "p2")
	mia := joinAs(t, d, miaCode, "mia-mac", "mac", "n-mia")["result"].(map[string]any)

	owner := helloAs(t, d, box["token"].(string))
	if got := machines(t, owner); got["n-box"] != "p1 true" || got["n-mia"] != "p2 true" {
		t.Fatalf("joined On: %v", got)
	}
	if r := set(owner, "n-box", switchOff); r["result"] == nil {
		t.Fatalf("off: %v", r)
	}
	if got := machines(t, owner); got["n-box"] != "p1 false" || len(got) != 2 {
		t.Fatalf("an Off machine is listed as Off: %v", got)
	}
	if r := set(owner, "n-mia", switchOff); gate(r) != "person" {
		t.Fatalf("another person switched Mia's machine: %v", r)
	}
	miaC := helloAs(t, d, mia["token"].(string))
	if r := set(miaC, "n-mia", switchOff); r["result"] == nil {
		t.Fatalf("Mia cannot switch her own machine: %v", r)
	}
	if startsHeld(owner) != nil {
		t.Fatal("starts held while the master's own machine is On")
	}
	if _, _, err := devices.EnsureOwn(dbpkg.DeviceStore{DB: d.db}, d.nodes.Self, "main", "mac", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if r := set(owner, d.nodes.Self, switchOff); r["result"] == nil {
		t.Fatalf("the master's own machine is not switched by its person: %v", r)
	}
	if got := startsHeld(owner); got != "no_device_on" {
		t.Fatalf("every machine Off: starts_held %v", got)
	}
	r = miaC.ask(`{"jsonrpc":"2.0","id":8,"method":"daemon.resume","params":{"request_id":"resume-1"}}`)
	if said, _ := r["result"].(map[string]any)["said"].(string); !strings.Contains(said, "mia-mac is switched On") {
		t.Fatalf("a resume with no machine On does not switch the caller's: %v", r)
	}
	r = owner.ask(`{"jsonrpc":"2.0","id":8,"method":"daemon.resume","params":{"request_id":"resume-2"}}`)
	if said, _ := r["result"].(map[string]any)["said"].(string); said != "New work was not paused." {
		t.Fatalf("a second resume, one machine On: %v", r)
	}
	if got := machines(t, owner); got["n-box"] != "p1 false" || got["n-mia"] != "p2 true" || startsHeld(owner) != nil {
		t.Fatalf("after the resume: %v", got)
	}

	again, _ := pairCode(d.dev)
	if r := joinAs(t, d, again, "box", "server", "n-mia"); gate(r) != "already_joined" || errText(r) != "box has already joined" {
		t.Fatalf("a machine joined as another person's: %v", r)
	}
	again, _ = pairCode(d.dev)
	if r := joinAs(t, d, again, "box", "server", d.nodes.Self); gate(r) != "already_joined" || errText(r) != "box has already joined" {
		t.Fatalf("a machine joined as the master's own: %v", r)
	}
	again, _ = pairCode(d.dev)
	rejoined, _ := joinAs(t, d, again, "box", "server", "n-box")["result"].(map[string]any)
	if rejoined == nil || rejoined["device"] != box["device"] || rejoined["node"] != "n-box" {
		t.Fatalf("a machine that joined again is not its one device and node: %v", rejoined)
	}
	if got := machines(t, helloAs(t, d, rejoined["token"].(string))); got["n-box"] != "p1 true" || len(got) != 2 {
		t.Fatalf("a machine that joined again is not On, or was added: %v", got)
	}
	if r := joinAs(t, d, again, "box", "server", ""); r["error"] == nil {
		t.Fatalf("a server joined with no node id: %v", r)
	}
	for _, q := range []sqltext.SQL{
		"INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(91, 'far', '/far', 0, 'n-mia')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(91, 'a', 'bob', 'amy', 1, 'n-mia')",
		"INSERT INTO agent_state(agent, state, updated, node) VALUES('far-a', 'IDLE', 1, 'n-mia')",
	} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if found, err := d.dev.Revoke(mia["device"].(string)); !found || err != nil {
		t.Fatal(found, err)
	}
	var n int
	d.db.QueryRow("SELECT COUNT(*) FROM nodes WHERE id = 'n-mia'").Scan(&n)
	if n != 0 {
		t.Fatal("revoking the device kept its node row")
	}
	var named int
	if err := d.db.QueryRow("SELECT (SELECT COUNT(*) FROM workspaces WHERE machine = 'n-mia') + " +
		"(SELECT COUNT(*) FROM agent_state WHERE node IS NOT NULL)").Scan(&named); err != nil {
		t.Fatal(err)
	}
	if named != 0 {
		t.Fatalf("after the revoke %d rows still name the machine that left", named)
	}
	if machine, _, err := team.WorkspaceMachine(d.db, 91); err != nil || machine != d.nodes.Self {
		t.Fatalf("its workspace goes to the main computer: %q %v", machine, err)
	}
	var device string
	if err := d.db.QueryRow("SELECT device FROM tasks WHERE id = 91").Scan(&device); err != nil || device != "n-mia" {
		t.Fatalf("the task must keep its device until moved: %q %v", device, err)
	}
}

// hl device join redeems the link's code at the master, pinned to its fingerprint, and keeps what it answers.
func TestJoinRedeemsTheLinkPinnedToItsFingerprintAndKeepsTheMaster(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	home := t.TempDir()
	t.Cleanup(func() {
		_ = joined.Forget(home)
		_ = joined.ForgetBoard(home)
	})
	_, uri := pairCode(d.dev)
	fp := networkFingerprint(d)
	if _, err := hlclient.Join(home, strings.Replace(uri, fp, strings.Repeat("0", len(fp)), 1), "box", "server", "n-box", ""); err == nil {
		t.Fatal("joined a master whose certificate is not the link's")
	}
	_, uri = pairCode(d.dev)
	m, err := hlclient.Join(home, uri, "box", "server", "n-box", "hw-box")
	if err != nil {
		t.Fatal(err)
	}
	known, _ := d.dev.Know(m.Token)
	if kept, ok := joined.Of(home); !ok || !reflect.DeepEqual(kept, m) || m.First() != networkAddr(d) || !known {
		t.Fatalf("%+v %v", kept, ok)
	}
	if v, _ := joined.BoardOf(home); v != joined.OwnBoard { // its board, set aside at the runner's start, is its own to put back
		t.Fatalf("the join recorded the board as %q", v)
	}
	var on bool
	if err := d.db.QueryRow("SELECT working FROM nodes WHERE device = ?", m.Device).Scan(&on); err != nil || !on {
		t.Fatal("joined Off")
	}

	again := t.TempDir() // the same machine from a new home: it takes the node it had; one that set its board aside keeps its record
	t.Cleanup(func() {
		_ = joined.Forget(again)
		_ = joined.ForgetBoard(again)
	})
	if err := joined.KeepBoard(again, "db.set-aside-100.sqlite"); err != nil {
		t.Fatal(err)
	}
	_, uri = pairCode(d.dev)
	if m2, err := hlclient.Join(again, uri, "box", "server", "n-new", "hw-box"); err != nil || m2.Device != m.Device || joined.NodeIDOf(again) != "n-box" {
		t.Fatalf("joined again: %+v %v, node %q", m2, err, joined.NodeIDOf(again))
	}
	if v, _ := joined.BoardOf(again); v != "db.set-aside-100.sqlite" {
		t.Fatalf("a join again recorded the board as %q", v)
	}
}

func TestDirectJoinKeepsItsPersonsLoginOwnerBeforeTheRunnerStarts(t *testing.T) {
	t.Parallel()
	master := startNet(t)
	primary := "primary@example.com"
	other := "other@example.com"
	if err := accountsrv.Save(master.cfg.Home, accountsrv.Kept{Server: "https://accounts.example.test", Key: "test", Email: primary, Own: true}); err != nil {
		t.Fatal(err)
	}
	person, _ := member(t, master, "Member")
	if err := accountsrv.KeepPersonAccount(master.cfg.Home, person, accountsrv.Account{Email: other}); err != nil {
		t.Fatal(err)
	}
	code, _, door, _, ok := master.dev.PairOn(time.Minute, "", person)
	if !ok {
		t.Fatal("no direct pairing door")
	}
	engine := t.TempDir()
	if _, err := hlclient.Join(engine, devices.WebLink(door, code), "engine", "mac", "n-engine", ""); err != nil {
		t.Fatal(err)
	}
	if got, want := accountsrv.LoginOwnerOf(engine), accountsrv.LoginOwnerKey(other); got != want {
		t.Fatal("the direct join did not keep the paired person's key")
	}
	if got := runner.LoginHome(engine, master.cfg.Home); got != engine {
		t.Fatal("the new runner would borrow accounts from a different Handline account")
	}
}

// node.status names the device each lent machine joined as, null on a master with no device of its own, and its CPU limit setting;
// cores and battery are null before a heartbeat.
func TestNodeStatusNamesEachMachinesDeviceAndItsCPULimit(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	code, _ := pairCode(d.dev)
	box := joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)
	c := helloAs(t, d, box["token"].(string))
	dev := box["device"].(string)
	row := func(id string) map[string]any {
		for _, n := range c.ask(`{"jsonrpc":"2.0","id":5,"method":"node.status","params":{}}`)["result"].(map[string]any)["nodes"].([]any) {
			if r := n.(map[string]any); r["id"] == id {
				return r
			}
		}
		t.Fatalf("no row for %s", id)
		return nil
	}
	setCPU := func(v string) map[string]any {
		value := `"value":` + v
		if v == "null" {
			value = `"reset":true`
		}
		return c.ask(`{"jsonrpc":"2.0","id":7,"method":"setting.set","params":{"key":"cpu_limit_pct","device":"n-box",` + value +
			`,"request_id":"cpu-` + v + `"}}`)
	}
	if r := row("n-box"); r["device"] != dev || r["cpu_limit_pct"] != nil || r["cores"] != nil || r["battery"] != nil {
		t.Fatalf("the lent machine's row: %v", r)
	}
	if r := row(joined.NodeIDOf(d.cfg.Home)); r["device"] != nil {
		t.Fatalf("the master's own row names a device: %v", r)
	}
	d.nodes.Hear("n-box", runner.Beat{Battery: true, Load: runner.Load{Cores: 8, CPU: new(37.6), RAMTotal: 16 << 30, RAMFree: 4 << 30, AgentsRSS: 2 << 30}}, time.Now())
	if r := row("n-box"); r["battery"] != true || r["cores"] != float64(8) || r["ram_total"] != float64(16<<30) || r["cpu_pct"] != float64(38) {
		t.Fatalf("after a heartbeat: %v", r)
	}
	if r := setCPU("50"); r["result"] == nil || row("n-box")["cpu_limit_pct"] != float64(50) || row("n-box")["on"] != true {
		t.Fatalf("cpu_limit_pct 50: %v %v", r, row("n-box"))
	}
	if r := setCPU("60"); r["error"] == nil {
		t.Fatalf("a limit of 60%% was taken: %v", r)
	}
	if r := setCPU("null"); r["result"] == nil || row("n-box")["cpu_limit_pct"] != nil {
		t.Fatalf("null did not take the limit off: %v %v", r, row("n-box"))
	}
}

// A machine's row says whether it is on the relay, what marks its network and whether the limit on cellular data holds, which
// setting.set turns off; an offline one says neither mark nor relay.
func TestAMachinesRowSaysItsLinkAndItsPersonTurnsTheCellularLimitOff(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	code, _ := pairCode(d.dev)
	box := joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)
	c := helloAs(t, d, box["token"].(string))
	row := func() map[string]any {
		for _, n := range c.ask(`{"jsonrpc":"2.0","id":5,"method":"node.status","params":{}}`)["result"].(map[string]any)["nodes"].([]any) {
			if r := n.(map[string]any); r["id"] == "n-box" {
				return r
			}
		}
		t.Fatal("no row for n-box")
		return nil
	}
	if r := row(); r["cellular_limit"] != true || r["metered"] != nil || r["relayed"] != false {
		t.Fatalf("before a heartbeat: %v", r)
	}
	d.nodes.Hear("n-box", runner.Beat{Metered: true, LowData: true}, time.Now())
	if r := row(); r["metered"] != "low_data" || r["cellular_limit"] != true {
		t.Fatalf("in Low Data Mode: %v", r)
	}
	set := func(value, request string) {
		got := c.ask(`{"jsonrpc":"2.0","id":7,"method":"setting.set","params":{"key":"cellular_limit","device":"n-box",` + value +
			`,"request_id":"` + request + `"}}`)
		if got["result"] == nil {
			t.Fatalf("setting.set %s: %v", value, got)
		}
	}
	d.nodes.Hear("n-box", runner.Beat{Metered: true}, time.Now())
	set(`"value":false`, "limit-off")
	if r := row(); r["metered"] != "cellular" || r["cellular_limit"] != false {
		t.Fatalf("the limit off: %v", r)
	}
	if _, held := d.nodes.Held("n-box"); held {
		t.Fatal("held with the limit off")
	}
	set(`"reset":true`, "limit-reset")
	if r := row(); r["cellular_limit"] != true {
		t.Fatalf("reset: %v", r)
	}
}

// Switching a machine Off moves the nodes feed, and the devices topic rides with the others on one subscribe.
func TestSwitchingAMachineMovesTheNodesFeedAndDevicesRidesWithTheOtherTopics(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth, cfg.Watch = fakeAuth{key: "k", agent: "a"}, true
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	code, _ := pairCode(d.dev)
	box := joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)
	c := helloAs(t, d, box["token"].(string))
	for i := 0; i < 2; i++ { // the client sends every topic it follows in each subscribe
		if r := c.ask(`{"jsonrpc":"2.0","id":20,"method":"subscribe","params":{"topics":["nodes","devices","status"]}}`); r["result"] == nil {
			t.Fatalf("subscribe: %v", r)
		}
	}
	if err := c.ws.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":21,"method":"setting.set","params":{"key":"on","device":"n-box","value":false,"request_id":"set-off"}}`)); err != nil {
		t.Fatal(err)
	}
	// device.changed is live; nodes.changed comes from the watcher's next look at the board. That each comes once is
	// TestASubscribeReplacesTheConnectionsSubscriptionsItCovers's (data/stream).
	seen := map[string]int{}
	for end := time.Now().Add(hangWait); seen["nodes.changed"] == 0 || seen["device.changed"] == 0; {
		m, ok := c.next(time.Until(end))
		if !ok {
			t.Fatalf("after the switch: %v", seen)
		}
		if m["id"] == float64(21) && m["result"] == nil {
			t.Fatalf("setting.set: %v", m)
		}
		if m["method"] == "event" {
			seen[m["params"].(map[string]any)["type"].(string)]++
		}
	}
}
