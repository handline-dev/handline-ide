package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/devices"
)

// clusterOf is a master with its own device and a lent box of the owner's that has beaten once, and the founder's own app on the socket.
func clusterOf(t *testing.T) (d *Daemon, own, box string, app *client) {
	t.Helper()
	dir, err := os.MkdirTemp("", "hl") // short: a socket's path is bounded
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	cfg := tlsConfig(t, dir)
	cfg.SocketFile, cfg.Auth = filepath.Join(dir, "d.sock"), fakeAuth{key: "k"}
	if d, err = Start(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	d.nodes.Version = "0.42.1+1a2b3c4" // a release's build, as the app carries it: a test binary's own is a bare revision
	if _, err := d.db.Exec("INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT OR IGNORE INTO nodes(id, name, joined_at, lending, person) VALUES(?, 'this mac', 1, 'run', 1)", d.nodes.Self); err != nil {
		t.Fatal(err)
	}
	if _, own, err = devices.EnsureOwn(d.db, d.nodes.Self, "this mac", "mac", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	code, _, _ := d.dev.Pair(time.Minute)
	box = joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)["device"].(string)
	d.nodes.Hear("n-box", runner.Beat{Version: "v0", Platform: "plan9/mips", Load: runner.Load{Cores: 4, Load1: 2, RAMTotal: 16 << 30, RAMFree: 4 << 30}},
		time.Now())
	app = dial(t, d)
	if r := app.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"electron","protocol":1,"key":"k"}}`); r["result"] == nil {
		t.Fatalf("hello: %v", r)
	}
	return d, own, box, app
}

func rowsByID(t *testing.T, c *client) map[string]map[string]any {
	t.Helper()
	r := c.raw(t, `{"jsonrpc":"2.0","id":3,"method":"devices.list","params":{}}`)
	list, ok := r["result"].(map[string]any)["devices"].([]any)
	if !ok {
		t.Fatalf("devices.list: %v", r)
	}
	out := map[string]map[string]any{}
	for _, x := range list {
		row := x.(map[string]any)
		out[row["id"].(string)] = row
	}
	return out
}

// devices.list carries each machine's agents, load and version, and the version its Update installs: the master's own from its app,
// a lent one's from its heartbeat; a phone has none of them and is online while connected.
func TestDevicesListCarriesEachMachinesAgentsLoadAndVersion(t *testing.T) {
	d, own, box, app := clusterOf(t)
	_, phone := redeemAs(t, d, "phone", "ios")
	for _, q := range []string{
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'RUNNING', 1, 'hl-a1'), ('a2', 'IDLE', 1, 'hl-a2'), ('a3', 'RUNNING', 1, '')",
		"INSERT INTO agent_state(agent, state, updated, terminal, closed_at) VALUES('a4', 'RUNNING', 1, 'hl-a4', 5)",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('b1', 'RUNNING', 1, 'n-box:%1'), ('b2', 'IDLE', 1, 'n-box:%2')",
		"INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('b1', 'n-box', '%1', 1), ('b2', 'n-box', '%2', 1)",
	} {
		if _, err := d.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	hl := founderOn(t, d)
	if gate := gateOf(hl.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"9","ready":"9.1"}}`)); gate != "app" {
		t.Fatalf("app.state from another client than the app: gate %q", gate)
	}
	rows := rowsByID(t, app)
	m := rows[own]
	if m["master"] != true || m["online"] != true || fmt.Sprint(m["agents"]) != "map[total:2 working:1]" || m["update_to"] != "0.43.0" ||
		m["version"] != orNilStr(d.nodes.Version) {
		t.Fatalf("the master's row: %v", m)
	}
	b := rows[box]
	if b["master"] != false || b["online"] != true || fmt.Sprint(b["agents"]) != "map[total:2 working:1]" || b["cpu_pct"] != float64(50) ||
		b["mem_pct"] != float64(75) || b["version"] != "v0" || b["update_to"] != nil {
		t.Fatalf("the lent box's row: %v", b)
	}
	d.nodes.Hear("n-box", runner.Beat{Version: "v0", Platform: "plan9/mips", App: &runner.App{Version: "0.42.1", Ready: "0.43.0"}}, time.Now())
	if b := rowsByID(t, app)[box]; b["update_to"] != "0.43.0" || b["cpu_pct"] != nil {
		t.Fatalf("the box with an app version ready and no load read: %v", b)
	}
	d.nodes.SetClock(func() time.Time { return time.Now().Add(time.Hour) })
	if b := rowsByID(t, app)[box]; b["online"] != false || b["agents"] != nil || b["cpu_pct"] != nil || b["version"] != "v0" {
		t.Fatalf("the box offline: %v", b)
	}
	if p := rows[phone]; p["online"] != false || p["agents"] != nil || p["version"] != nil || p["update_to"] != nil || p["master"] != false {
		t.Fatalf("the phone's row: %v", p)
	}
}

func orNilStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// The master's own Update asks its Mac app on the connection app.state came on and answers with the app's answer; a lent machine's
// waits for its heartbeat and is refused when none takes it. Update all answers once, with each machine updated or refused.
func TestUpdateAsksThisMacsAppAndALentMachineThroughItsHeartbeat(t *testing.T) {
	d, own, box, app := clusterOf(t)
	d.nodes.UpdateWait = 50 * time.Millisecond
	other := founderOn(t, d)
	update := func(dev string) map[string]any {
		return other.raw(t, `{"jsonrpc":"2.0","id":4,"method":"device.update","params":{"device":"`+dev+`","request_id":"u-`+dev+fmt.Sprint(time.Now().UnixNano())+`"}}`)
	}
	if gate := gateOf(update(own)); gate != "app" {
		t.Fatalf("no app open: gate %s", gate)
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	answer := func(reply string) map[string]any { // the app's side: the daemon's ask, then its answer
		got := make(chan map[string]any, 1)
		go func() { got <- update(own) }()
		ask := app.read(t)
		if ask["method"] != "app.update" || fmt.Sprint(ask["params"]) != "map[version:0.43.0]" {
			t.Errorf("the daemon's ask: %v", ask)
		}
		app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,%s}`, ask["id"], reply))
		return <-got
	}
	if r := answer(`"result":{}`); r["result"].(map[string]any)["accepted"] != true {
		t.Fatalf("the app installs: %v", r)
	}
	r := answer(`"error":{"code":-32000,"message":"0.43.0 is not the version ready here (none)","data":{"code":"refused"}}`)
	if gate := gateOf(r); gate != "app" || fmt.Sprint(r["error"].(map[string]any)["message"]) != "the Mac app did not install 0.43.0: 0.43.0 is not the version ready here (none)" {
		t.Fatalf("the app refuses: %v", r)
	}
	d.nodes.Hear("n-box", runner.Beat{Version: "v0", App: &runner.App{Version: "0.42.1", Ready: "0.43.0"}}, time.Now())
	if r := update("box"); gateOf(r) != "build" || !strings.Contains(fmt.Sprint(r["error"]), "no heartbeat from it took the update") {
		t.Fatalf("a lent box, by its name, no heartbeat answered: %v", r)
	}

	got := make(chan map[string]any, 1)
	go func() {
		got <- other.raw(t, `{"jsonrpc":"2.0","id":5,"method":"devices.update_all","params":{"request_id":"all"}}`)
	}()
	ask := app.read(t) // the master's own comes last, after the box's refusal
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{}}`, ask["id"]))
	all := (<-got)["result"].(map[string]any)
	if fmt.Sprint(all["updated"]) != "[map[device:"+own+" name:this mac]]" || len(all["refused"].([]any)) != 1 ||
		all["refused"].([]any)[0].(map[string]any)["device"] != box {
		t.Fatalf("update all: %v", all)
	}
}

// send writes line and reads nothing: an answer to the daemon's own ask.
func (c *client) send(t *testing.T, line string) {
	t.Helper()
	c.c.SetDeadline(time.Now().Add(hangWait))
	if _, err := c.c.Write([]byte(line + "\n")); err != nil {
		t.Fatal(err)
	}
}

// gateOf is the gate a refusal names, "" for none.
func gateOf(r map[string]any) string {
	e, _ := r["error"].(map[string]any)
	data, _ := e["data"].(map[string]any)
	gate, _ := data["gate"].(string)
	return gate
}

// A device's update_channel is what its Mac app reports, and setting.set asks that app: this Mac's on its app.state connection, a lent
// one's as its heartbeat says.
func TestADevicesUpdateChannelIsItsMacAppsOwnAndSetAsksTheApp(t *testing.T) {
	d, _, _, app := clusterOf(t)
	other := founderOn(t, d)
	channel := func(device string) map[string]any {
		r := other.raw(t, `{"jsonrpc":"2.0","id":6,"method":"settings.list","params":{"device":"`+device+`"}}`)
		for _, s := range r["result"].(map[string]any)["settings"].([]any) {
			if m := s.(map[string]any); m["key"] == "update_channel" {
				return m
			}
		}
		t.Fatalf("no update_channel: %v", r)
		return nil
	}
	if m := channel(""); m["value"] != nil {
		t.Fatalf("no app open: %v", m)
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"","channel":"stable","own":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	if m := channel(""); m["value"] != "stable" || m["default"] != "stable" || m["differs"] != false {
		t.Fatalf("the build's own: %v", m)
	}
	set := func(rid, answer string) map[string]any { // the app's side: the daemon's ask, then its answer
		got := make(chan map[string]any, 1)
		go func() {
			got <- other.raw(t, `{"jsonrpc":"2.0","id":7,"method":"setting.set","params":{"key":"update_channel","device":"","value":"nightly","request_id":"`+rid+`"}}`)
		}()
		ask := app.read(t)
		if ask["method"] != "app.set_channel" || fmt.Sprint(ask["params"]) != "map[channel:nightly]" {
			t.Fatalf("the daemon's ask: %v", ask)
		}
		app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":%s}`, ask["id"], answer))
		return <-got
	}
	if r := set("ch0", `{}`); gateOf(r) != "app" {
		t.Fatalf("an answer that does not say the channel: %v", r)
	}
	if r := set("ch1", `{"channel":"nightly"}`); r["result"].(map[string]any)["accepted"] != true {
		t.Fatalf("set: %v", r)
	}
	if m := channel(""); m["value"] != "nightly" || m["differs"] != true || m["changed_by"] == nil {
		t.Fatalf("after the app took it: %v", m)
	}
	d.nodes.Hear("n-box", runner.Beat{Version: "v0", App: &runner.App{Version: "0.42.1", Channel: "canary", Own: "nightly"}}, time.Now())
	if m := channel("n-box"); m["value"] != "canary" || m["default"] != "nightly" || m["differs"] != true {
		t.Fatalf("a lent Mac's, from its heartbeat: %v", m)
	}
}

// The cluster's newest is the newest version any Mac's app runs or has ready when newer than the master's build: node.status says it,
// the master's row updates to it, and a lent Mac on the master's build has no Update of its own, its engine following the master.
// The master's Update asks its app for that version though it has none ready; the app checks its channel, and once it says it has it
// ready the daemon asks again.
func TestTheClustersNewestVersionIsTheMastersUpdate(t *testing.T) {
	d, own, box, app := clusterOf(t)
	newest := func() any {
		r := app.raw(t, `{"jsonrpc":"2.0","id":6,"method":"node.status","params":{}}`)
		return r["result"].(map[string]any)["newest"]
	}
	if got := newest(); got != "" {
		t.Fatalf("nothing newer known: %v", got)
	}
	d.nodes.Hear("n-box", runner.Beat{Version: d.nodes.Version, App: &runner.App{Version: "0.42.2", Ready: ""}}, time.Now())
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":""}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	rows := rowsByID(t, app)
	if got := newest(); got != "0.42.2" || rows[own]["update_to"] != "0.42.2" || rows[box]["update_to"] != nil {
		t.Fatalf("a lent Mac's app on 0.42.2: newest %v, the master's row %v, the box's %v", got, rows[own], rows[box])
	}

	other := founderOn(t, d)
	got := make(chan map[string]any, 1)
	go func() {
		got <- other.raw(t, `{"jsonrpc":"2.0","id":5,"method":"devices.update_all","params":{"request_id":"all"}}`)
	}()
	ask := app.read(t)
	if ask["method"] != "app.update" || fmt.Sprint(ask["params"]) != "map[version:0.42.2]" {
		t.Fatalf("the daemon's ask with none ready: %v", ask)
	}
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{"checking":true}}`, ask["id"]))
	all := (<-got)["result"].(map[string]any)
	if fmt.Sprint(all["updated"]) != "[map[device:"+own+" name:this mac]]" || len(all["refused"].([]any)) != 0 {
		t.Fatalf("update all, the box on the master's build left out: %v", all)
	}

	app.send(t, `{"jsonrpc":"2.0","id":7,"method":"app.state","params":{"version":"0.42.1","ready":"0.42.2"}}`)
	var again map[string]any
	for range 2 { // the answer to app.state and the daemon's ask, in either order
		if m := app.read(t); m["method"] == "app.update" {
			again = m
		}
	}
	if again == nil || fmt.Sprint(again["params"]) != "map[version:0.42.2]" {
		t.Fatalf("once ready, the daemon asks again: %v", again)
	}
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{}}`, again["id"]))
	app.send(t, `{"jsonrpc":"2.0","id":8,"method":"app.state","params":{"version":"0.42.1","ready":"0.42.2"}}`)
	if r := app.read(t); r["method"] != nil {
		t.Fatalf("the ask was made once: %v", r)
	}
}
