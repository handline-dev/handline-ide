package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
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
	d := startNet(t)
	if _, err := d.db.Exec("INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	code, _, _ := d.dev.Pair(time.Minute)
	r := joinAs(t, d, code, "box", "server", "n-box")
	box, _ := r["result"].(map[string]any)
	if box == nil {
		t.Fatalf("redeem: %v", r)
	}
	miaCode, _, _, _, _ := d.dev.PairOn(time.Minute, "", "p2")
	mia := joinAs(t, d, miaCode, "mia-mac", "mac", "n-mia")["result"].(map[string]any)

	owner := helloAs(t, d, box["token"].(string))
	list := owner.ask(`{"jsonrpc":"2.0","id":2,"method":"devices.list","params":{}}`)["result"].(map[string]any)["devices"].([]any)
	for _, v := range list {
		if dev := v.(map[string]any); dev["on"] != true && dev["master"] != true {
			t.Fatalf("a joined machine is not On: %v", dev)
		}
	}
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
	if _, _, err := devices.EnsureOwn(d.db, d.nodes.Self, "main", "mac", "", time.Now()); err != nil {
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

	again, _, _ := d.dev.Pair(time.Minute)
	if r := joinAs(t, d, again, "box", "server", "n-mia"); gate(r) != "already_joined" {
		t.Fatalf("a machine joined as another person's: %v", r)
	}
	again, _, _ = d.dev.Pair(time.Minute)
	if r := joinAs(t, d, again, "box", "server", d.nodes.Self); gate(r) != "already_joined" {
		t.Fatalf("a machine joined as the master's own: %v", r)
	}
	again, _, _ = d.dev.Pair(time.Minute)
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
	if found, err := d.dev.Revoke(mia["device"].(string)); !found || err != nil {
		t.Fatal(found, err)
	}
	var n int
	d.db.QueryRow("SELECT COUNT(*) FROM nodes WHERE id = 'n-mia'").Scan(&n)
	if n != 0 {
		t.Fatal("revoking the device kept its node row")
	}
}

// A home that joined a master sets the board it ran alone on aside at its next start, unchanged, and opens a new one; the start after
// keeps the new one.
func TestAJoinedHomeSetsItsOwnBoardAsideOnceAndOpensANewOne(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	start := func() *Daemon {
		d, err := Start(cfg)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := start()
	d.db.Exec("INSERT INTO meta(name, value, updated) VALUES('mine', 'old board', 0)")
	d.Close()

	m := joined.Master{Addr: "master:1", Token: "hld_x", Device: "dev_1", At: 7}
	if err := joined.Keep(cfg.Home, m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { joined.Forget(cfg.Home) })
	for range 2 {
		d = start()
		var v string
		if d.db.QueryRow("SELECT value FROM meta WHERE name = 'mine'").Scan(&v); v != "" {
			t.Fatal("the joined home still opens its old board")
		}
		d.Close()
	}
	aside, _ := filepath.Glob(filepath.Join(filepath.Dir(cfg.DBFile), "db.set-aside-*.sqlite"))
	if len(aside) != 1 {
		t.Fatalf("set aside: %v", aside)
	}
	if b, _ := os.ReadFile(aside[0]); !strings.Contains(string(b), "old board") {
		t.Fatal("the board set aside is not the old one, unchanged")
	}
}

// hl device join redeems the link's code at the master, pinned to its fingerprint, and keeps what it answers.
func TestJoinRedeemsTheLinkPinnedToItsFingerprintAndKeepsTheMaster(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	d := startNet(t)
	home := t.TempDir()
	t.Cleanup(func() { joined.Forget(home) })
	_, _, uri := d.dev.Pair(time.Minute)
	fp := d.NetworkFingerprint()
	if _, err := hlclient.Join(home, strings.Replace(uri, fp, strings.Repeat("0", len(fp)), 1), "box", "server", "n-box", ""); err == nil {
		t.Fatal("joined a master whose certificate is not the link's")
	}
	_, _, uri = d.dev.Pair(time.Minute)
	m, err := hlclient.Join(home, uri, "box", "server", "n-box", "hw-box")
	if err != nil {
		t.Fatal(err)
	}
	known, _ := d.dev.Know(m.Token)
	if kept, ok := joined.Of(home); !ok || kept != m || m.Addr != d.NetworkAddr() || !known {
		t.Fatalf("%+v %v", kept, ok)
	}
	var on bool
	if err := d.db.QueryRow("SELECT working FROM nodes WHERE device = ?", m.Device).Scan(&on); err != nil || !on {
		t.Fatal("joined Off")
	}

	again := t.TempDir() // the same machine from a new home: it takes the node it had
	t.Cleanup(func() { _ = joined.Forget(again) })
	_, _, uri = d.dev.Pair(time.Minute)
	if m2, err := hlclient.Join(again, uri, "box", "server", "n-new", "hw-box"); err != nil || m2.Device != m.Device || joined.NodeIDOf(again) != "n-box" {
		t.Fatalf("joined again: %+v %v, node %q", m2, err, joined.NodeIDOf(again))
	}
}

// node.status names the device each lent machine joined as, null on the master's own row, and its CPU limit setting;
// load and battery are null before a heartbeat. The battery switch and the reclaim time are settings.
func TestNodeStatusNamesEachMachinesDeviceAndItsCPULimit(t *testing.T) {
	d := startNet(t)
	code, _, _ := d.dev.Pair(time.Minute)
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
	if r := row("n-box"); r["device"] != dev || r["cpu_limit_pct"] != nil || r["load"] != nil || r["battery"] != nil {
		t.Fatalf("the lent machine's row: %v", r)
	}
	if r := row(joined.NodeIDOf(d.cfg.Home)); r["device"] != nil {
		t.Fatalf("the master's own row names a device: %v", r)
	}
	d.nodes.Hear("n-box", runner.Beat{Battery: true, Load: runner.Load{Cores: 8, CPU: 37.6, RAMTotal: 16 << 30, RAMFree: 4 << 30, AgentsRSS: 2 << 30}}, time.Now())
	if r := row("n-box"); r["battery"] != true || fmt.Sprint(r["load"]) != "map[agents_rss:2.147483648e+09 cores:8 cpu_pct:38 ram_free:4.294967296e+09 ram_total:1.7179869184e+10]" {
		t.Fatalf("after a heartbeat: load %v, battery %v", r["load"], r["battery"])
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

	got := c.ask(`{"jsonrpc":"2.0","id":8,"method":"settings.get","params":{}}`)["result"].(map[string]any)["values"].(map[string]any)
	if got["node_battery_switch"] != false || got["node_reclaim_s"] != float64(1800) {
		t.Fatalf("settings.get: battery %v, reclaim %v", got["node_battery_switch"], got["node_reclaim_s"])
	}
	if r := c.ask(`{"jsonrpc":"2.0","id":9,"method":"setting.set","params":{"key":"node_battery_switch","value":true,"request_id":"s-1"}}`); r["result"] == nil {
		t.Fatalf("%v", r)
	}
	if r := c.ask(`{"jsonrpc":"2.0","id":10,"method":"setting.set","params":{"key":"node_reclaim_s","value":600,"request_id":"s-2"}}`); r["result"] == nil {
		t.Fatalf("setting.set: %v", r)
	}
	got = c.ask(`{"jsonrpc":"2.0","id":8,"method":"settings.get","params":{}}`)["result"].(map[string]any)["values"].(map[string]any)
	if got["node_battery_switch"] != true || got["node_reclaim_s"] != float64(600) {
		t.Fatalf("after setting.set: battery %v, reclaim %v", got["node_battery_switch"], got["node_reclaim_s"])
	}
}

// Switching a machine Off moves the nodes feed, and the devices topic rides with the others on one subscribe.
func TestSwitchingAMachineMovesTheNodesFeedAndDevicesRidesWithTheOtherTopics(t *testing.T) {
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth, cfg.Watch = fakeAuth{key: "k", agent: "a"}, true
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	code, _, _ := d.dev.Pair(time.Minute)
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
