package daemon

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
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
	cfg.UpdateEvery = time.Hour // each test steps the cluster update itself
	cfg.Load = &procload.Tracker{
		Table:   func() ([]procload.Raw, error) { return nil, nil },
		Listen:  func() ([]procload.Listener, error) { return nil, nil },
		Machine: func() (sysres.Machine, error) { return sysres.Machine{RAMTotal: 32 << 30, RAMFree: 8 << 30}, nil },
		Disk:    func(string) (int64, int64, error) { return 0, 0, nil },
	}
	if d, err = Start(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	d.nodes.Version = "0.42.1+1a2b3c4" // a release's build, as the app carries it: a test binary's own is a bare revision
	if _, err := d.db.Exec("INSERT INTO people(display_name, role, created_at) VALUES('Mia', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT OR IGNORE INTO nodes(id, joined_at, working, person) VALUES(?, 1, 1, 1)", d.nodes.Self); err != nil {
		t.Fatal(err)
	}
	if _, own, err = devices.EnsureOwn(dbpkg.DeviceStore{DB: d.db}, d.nodes.Self, "this mac", "mac", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	box = joinAs(t, d, code, "box", "server", "n-box")["result"].(map[string]any)["device"].(string)
	d.nodes.Hear("n-box", runner.Beat{Version: "v0", Platform: "plan9/mips", Load: runner.Load{Cores: 4, CPU: new(50.0), RAMTotal: 16 << 30, RAMFree: 4 << 30}},
		time.Now())
	app = dial(t, d)
	if r := app.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"electron","protocol":1,"key":"k"}}`); r["result"] == nil {
		t.Fatalf("hello: %v", r)
	}
	return d, own, box, app
}

// rowsByDevice is node.status's machines by the device each joined as.
func rowsByDevice(t *testing.T, c *client) map[string]map[string]any {
	t.Helper()
	r := c.raw(t, `{"jsonrpc":"2.0","id":3,"method":"node.status","params":{}}`)
	list, ok := r["result"].(map[string]any)["nodes"].([]any)
	if !ok {
		t.Fatalf("node.status: %v", r)
	}
	out := map[string]map[string]any{}
	for _, x := range list {
		row := x.(map[string]any)
		if dev, _ := row["device"].(string); dev != "" {
			out[dev] = row
		}
	}
	return out
}

// node.status carries each machine's agents, load and version, and the version its Update installs: the master's own from its app,
// a lent one's from its heartbeat.
func TestNodeStatusCarriesEachMachinesAgentsLoadAndVersion(t *testing.T) {
	d, own, box, app := clusterOf(t)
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
	if err := d.load.Sample(time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	rows := rowsByDevice(t, app)
	m := rows[own]
	if m["master"] != true || m["online"] != true || fmt.Sprint(m["agents"]) != "map[keys:[a1 a2] total:2 working:1]" || m["update_to"] != "0.43.0" ||
		m["version"] != orNilStr(d.nodes.Version) {
		t.Fatalf("the master's row: %v", m)
	}
	if m["cores"] != float64(runtime.NumCPU()) || m["ram_total"] != float64(32<<30) {
		t.Fatalf("the master's cores and memory are its sampler's: %v %v", m["cores"], m["ram_total"])
	}
	b := rows[box]
	if b["master"] != false || b["online"] != true || fmt.Sprint(b["agents"]) != "map[keys:[b1 b2] total:2 working:1]" || b["cpu_pct"] != float64(50) ||
		b["mem_pct"] != float64(75) || b["cores"] != float64(4) || b["ram_total"] != float64(16<<30) || b["version"] != "v0" || b["update_to"] != nil {
		t.Fatalf("the lent box's row: %v", b)
	}
	d.nodes.Hear("n-box", runner.Beat{Version: "v0", Platform: "plan9/mips", App: &runner.App{Version: "0.42.0", Ready: "0.44.0", Channel: "canary"}}, time.Now())
	if b := rowsByDevice(t, app)[box]; b["update_to"] != "0.42.1" || b["cpu_pct"] != nil || b["cores"] != nil || b["ram_total"] != nil {
		t.Fatalf("the box with its app behind the master's release and no load read: %v", b)
	}
	d.nodes.SetClock(func() time.Time { return time.Now().Add(time.Hour) })
	if b := rowsByDevice(t, app)[box]; b["online"] != false || b["agents"] != nil || b["cpu_pct"] != nil || b["version"] != "v0" {
		t.Fatalf("the box offline: %v", b)
	}
}

// devices.list is what was paired, the master's own device marked: no fact of a machine is on it.
func TestDevicesListCarriesNoFactOfAMachine(t *testing.T) {
	_, own, _, app := clusterOf(t)
	for _, v := range app.raw(t, `{"jsonrpc":"2.0","id":4,"method":"devices.list","params":{}}`)["result"].(map[string]any)["devices"].([]any) {
		dev := v.(map[string]any)
		if dev["master"] != (dev["id"] == own) {
			t.Fatalf("devices.list marks the master's own device: %v", dev)
		}
		for _, fact := range []string{"on", "online", "agents", "cpu_pct", "mem_pct", "cores", "ram_total", "version", "update_to"} {
			if _, has := dev[fact]; has {
				t.Fatalf("devices.list carries a machine's %s: %v", fact, dev)
			}
		}
	}
}

// The master's Update offer is the version its app has ready, so a screen showing it reads the machines again whenever that version
// changes, the app going away with one included, and not on an app.state that leaves it as it was.
func TestTheAppsReadyVersionChangingSaysTheMachinesChanged(t *testing.T) {
	d, _, _, app := clusterOf(t)
	told := make(chan struct{}, 8)
	d.app.mu.Lock()
	d.app.readyChanged = func() { told <- struct{}{} }
	d.app.mu.Unlock()
	state := func(ready string) {
		t.Helper()
		if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"`+ready+`"}}`); r["result"] == nil {
			t.Fatalf("app.state: %v", r)
		}
	}
	count := func() int { return len(told) }
	state("0.43.0")
	state("0.43.0")
	if n := count(); n != 1 {
		t.Fatalf("a version ready, then the same again: told %d times, want 1", n)
	}
	state("")
	if n := count(); n != 2 {
		t.Fatalf("the ready version gone: told %d times, want 2", n)
	}
	state("0.44.0")
	app.c.Close()
	for end := time.Now().Add(hangWait); count() < 4; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the app closing with a version ready was not told")
		}
	}
}

func orNilStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// The master's own Update asks its Mac app on the connection app.state came on and answers with the app's answer. While it has an
// update, an Update of a lent machine and Update all update the master alone, the others following it; else a lent machine's Update
// waits for its heartbeat and is refused when none takes it.
func TestUpdateAsksTheMasterFirstThenALentMachineThroughItsHeartbeat(t *testing.T) {
	d, own, box, app := clusterOf(t)
	d.nodes.UpdateWait = 50 * time.Millisecond
	other := founderOn(t, d)
	call := func(line string) chan map[string]any {
		got := make(chan map[string]any, 1)
		go func() { got <- other.raw(t, line) }()
		return got
	}
	update := func(dev string) chan map[string]any {
		return call(`{"jsonrpc":"2.0","id":4,"method":"device.update","params":{"device":"` + dev + `","request_id":"u-` + dev + fmt.Sprint(time.Now().UnixNano()) + `"}}`)
	}
	if gate := gateOf(<-update(own)); gate != "app" {
		t.Fatalf("no app open: gate %s", gate)
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	d.nodes.Hear("n-box", runner.Beat{Version: "v0", App: &runner.App{Version: "0.42.0", Channel: "stable"}}, time.Now())
	answer := func(got chan map[string]any, reply string) map[string]any { // the app's side: the daemon's ask, then its answer
		ask := app.read(t)
		if ask["method"] != "app.update" || fmt.Sprint(ask["params"]) != "map[version:0.43.0]" {
			t.Errorf("the daemon's ask: %v", ask)
		}
		app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,%s}`, ask["id"], reply))
		return <-got
	}
	if r := answer(update(own), `"result":{}`); r["result"].(map[string]any)["accepted"] != true {
		t.Fatalf("the app installs: %v", r)
	}
	if r := answer(update("box"), `"result":{}`); r["result"].(map[string]any)["accepted"] != true {
		t.Fatalf("a lent box's Update, the master first: %v", r)
	}
	r := answer(update(own), `"error":{"code":-32000,"message":"no such release","data":{"code":"refused"}}`)
	if gate := gateOf(r); gate != "app" || fmt.Sprint(r["error"].(map[string]any)["message"]) != "the Mac app did not install 0.43.0: no such release" {
		t.Fatalf("the app refuses: %v", r)
	}
	start := time.Now()
	r = answer(update("box"), `"error":{"code":-32000,"message":"no such release","data":{"code":"refused"}}`)
	if gateOf(r) != "app" || !strings.Contains(fmt.Sprint(r["error"]), "no such release") || time.Since(start) < d.nodes.UpdateWait {
		t.Fatalf("a lent box's Update, the master refusing: the box waits for its heartbeat to take the present release, the master's reason said: %v", r)
	}
	all := answer(call(`{"jsonrpc":"2.0","id":5,"method":"devices.update_all","params":{"request_id":"all"}}`), `"result":{}`)["result"].(map[string]any)
	if fmt.Sprint(all["updated"]) != "[map[device:"+own+" master:true name:this mac]]" || len(all["refused"].([]any)) != 0 {
		t.Fatalf("update all, the master alone: %v", all)
	}

	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	if r := <-update("box"); gateOf(r) != "build" || !strings.Contains(fmt.Sprint(r["error"]), "no heartbeat from it took the update") {
		t.Fatalf("a lent box, by its name, no heartbeat answered: %v", r)
	}
	all = (<-call(`{"jsonrpc":"2.0","id":5,"method":"devices.update_all","params":{"request_id":"all2"}}`))["result"].(map[string]any)
	if len(all["updated"].([]any)) != 0 || len(all["refused"].([]any)) != 1 || all["refused"].([]any)[0].(map[string]any)["device"] != box {
		t.Fatalf("update all, the master on its newest: %v", all)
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

// The master's update_channel is what its Mac app reports, and setting.set asks that app on its app.state connection; a lent Mac has
// none, as it runs the master's release.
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
	if m := channel("n-box"); m["value"] != nil {
		t.Fatalf("a lent Mac's: %v", m)
	}
	r := other.raw(t, `{"jsonrpc":"2.0","id":7,"method":"setting.set","params":{"key":"update_channel","device":"n-box","value":"nightly","request_id":"ch2"}}`)
	if gateOf(r) != "app" || !strings.Contains(fmt.Sprint(r["error"]), "only the main computer's picks a channel") {
		t.Fatalf("a lent Mac's set: %v", r)
	}
}

// The cluster's newest is the newest of the master's build, what the master's app's channel has and what each lent Mac's app runs:
// node.status says it when newer than the master's build, the master's row updates to it, and a lent Mac ahead is never taken back.
func TestTheClustersNewestVersionIsTheMastersUpdate(t *testing.T) {
	d, own, box, app := clusterOf(t)
	newest := func() any {
		r := app.raw(t, `{"jsonrpc":"2.0","id":6,"method":"node.status","params":{}}`)
		return r["result"].(map[string]any)["newest"]
	}
	d.nodes.Hear("n-box", runner.Beat{Version: d.nodes.Version, App: &runner.App{Version: "0.42.2", Ready: "0.42.3", Channel: "stable"}}, time.Now())
	if got, rows := newest(), rowsByDevice(t, app); got != "0.42.2" || rows[own]["update_to"] != "0.42.2" || rows[box]["update_to"] != nil {
		t.Fatalf("a lent Mac's app ahead: newest %v, the master's row %v, the box's %v", got, rows[own], rows[box])
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.42.4","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	rows := rowsByDevice(t, app)
	if got := newest(); got != "0.42.4" || rows[own]["update_to"] != "0.42.4" || rows[box]["update_to"] != nil {
		t.Fatalf("the master's app has 0.42.4: newest %v, the master's row %v, the box's %v", got, rows[own], rows[box])
	}
}

// An Update starts a cluster update to the cluster's newest release, which node.status shows and the master keeps in meta: each
// machine online at the press is updating until it runs it, and the update ends once none is, or gives up after its wait naming the
// ones that did not get there. An Update that updated nothing starts none. With none under way, Auto has the master's app install the
// cluster's newest once no window is open there.
func TestAClusterUpdateIsKeptUntilEveryMachineRunsItsVersion(t *testing.T) {
	d, _, _, app := clusterOf(t)
	other := founderOn(t, d)
	status := func() map[string]any {
		return other.raw(t, `{"jsonrpc":"2.0","id":6,"method":"node.status","params":{}}`)["result"].(map[string]any)
	}
	updating := func() map[string]bool {
		out := map[string]bool{}
		for _, n := range status()["nodes"].([]any) {
			row := n.(map[string]any)
			out[row["id"].(string)] = row["updating"] == true
		}
		return out
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	box := runner.Beat{Version: "v0", Platform: "plan9/mips", App: &runner.App{Version: "0.42.0", Channel: "stable"}}
	d.nodes.Hear("n-box", box, time.Now())
	got := make(chan map[string]any, 1)
	go func() {
		got <- other.raw(t, `{"jsonrpc":"2.0","id":5,"method":"devices.update_all","params":{"request_id":"all"}}`)
	}()
	ask := app.read(t)
	if fmt.Sprint(ask["params"]) != "map[version:0.43.0]" {
		t.Fatalf("the master's app asked: %v", ask)
	}
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{}}`, ask["id"]))
	<-got
	u, _ := status()["update"].(map[string]any)
	if u == nil || u["to"] != "0.43.0" || u["ended"] != false || !updating()[d.nodes.Self] || !updating()["n-box"] {
		t.Fatalf("pressed: %v, updating %v", u, updating())
	}
	pct := func() any { return status()["update"].(map[string]any)["pct"] }
	if got := pct(); got != float64(0) {
		t.Fatalf("no download told yet: %v", got)
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0","channel":"stable","progress":140}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	box.App.Progress = new(int)
	*box.App.Progress = 65
	d.nodes.Hear("n-box", box, time.Now())
	if got := pct(); got != float64(82) {
		t.Fatalf("the master's download from app.state (kept within 100), the box's from its heartbeat: %v", got)
	}
	box.App.Progress = nil
	var kept string
	if err := d.db.QueryRow("SELECT value FROM meta WHERE name = ?", clusterUpdateKey).Scan(&kept); err != nil || !strings.Contains(kept, `"to":"0.43.0"`) {
		t.Fatalf("kept for the master's restart: %q %v", kept, err)
	}
	d.nodes.Version = "0.43.0+5d6e7f8" // the master started again on it
	d.stepUpdate(time.Now())
	if up := updating(); up[d.nodes.Self] || !up["n-box"] || status()["update"] == nil {
		t.Fatalf("the master on it, the box not: %v", up)
	}
	box.App.Version, box.Version = "0.43.0", d.nodes.Version
	d.nodes.Hear("n-box", box, time.Now())
	d.stepUpdate(time.Now())
	if u := status()["update"]; u != nil || updating()["n-box"] {
		t.Fatalf("every machine on it: %v", u)
	}
	r := other.raw(t, `{"jsonrpc":"2.0","id":5,"method":"devices.update_all","params":{"request_id":"all2"}}`)
	if u := status()["update"]; u != nil || len(r["result"].(map[string]any)["updated"].([]any)) != 0 {
		t.Fatalf("an Update with nothing to update: %v, %v", u, r)
	}

	box.App.Version = "0.42.0"
	d.nodes.Hear("n-box", box, time.Now())
	d.pressUpdate()
	d.nodes.Version = "0.43.1+9a8b7c6" // the master went past it: not left waiting
	if updating()[d.nodes.Self] {
		t.Fatal("a master past the update's version is updating")
	}
	d.nodes.Version = "0.43.0+5d6e7f8"
	d.stepUpdate(time.Now().Add(clusterUpdateWait))
	u, _ = status()["update"].(map[string]any)
	if u == nil || u["ended"] != true || fmt.Sprint(u["failed"]) != "[map[name:box node:n-box reason:it did not get to 0.43.0 in 15 minutes]]" ||
		updating()["n-box"] {
		t.Fatalf("given up: %v", u)
	}

	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.43.0","ready":"0.44.0","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	done := make(chan struct{})
	go func() { d.stepUpdate(time.Now()); close(done) }()
	ask = app.read(t)
	if fmt.Sprint(ask["params"]) != "map[idle:true version:0.44.0]" {
		t.Fatalf("Auto's ask of the master's app: %v", ask)
	}
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"error":{"code":-32000,"message":"a window is open","data":{"code":"refused"}}}`, ask["id"]))
	<-done
}

// A master that refuses its own update leaves the cluster update on its present release, so the machines behind it still take it; an
// Update that updated nothing leaves none, and an undo never drops a later press's.
func TestAMasterRefusingItsUpdateKeepsTheClusterUpdateOnItsRelease(t *testing.T) {
	d, _, _, app := clusterOf(t)
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	undo, present := d.pressUpdate()
	if u := d.clusterUpdate(); u == nil || u.To != "0.43.0" {
		t.Fatalf("pressed: %+v", u)
	}
	present()
	if u := d.clusterUpdate(); u == nil || u.To != "0.42.1" || d.updatingTo() != "0.42.1" {
		t.Fatalf("the master refused: %+v", u)
	}
	undo()
	if u := d.clusterUpdate(); u != nil {
		t.Fatalf("undone: %+v", u)
	}
	undo, _ = d.pressUpdate()
	d.pressUpdate()
	undo()
	if d.clusterUpdate() == nil {
		t.Fatal("an undo dropped a later press")
	}
}

// A cluster update's pct never goes back: a machine's share is the most it told since the press, kept through its app quitting to
// install, a heartbeat that tells none and the master starting again, and a machine that got there counts whole. machines says each
// one's own.
func TestAClusterUpdatesPctNeverGoesBack(t *testing.T) {
	d, _, _, app := clusterOf(t)
	state := func(progress string) {
		t.Helper()
		if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0","channel":"stable"`+progress+`}}`); r["result"] == nil {
			t.Fatalf("app.state: %v", r)
		}
	}
	state("")
	hear := func(version string, progress *int) { // a fresh App each time: the registry keeps the one it hears
		d.nodes.Hear("n-box", runner.Beat{Version: "v0", Platform: "plan9/mips", App: &runner.App{Version: version, Channel: "stable", Progress: progress}},
			time.Now())
	}
	hear("0.42.0", nil)
	d.pressUpdate()
	last := -1
	step := func(what string, wantDone, wantPct, wantMaster, wantBox int) {
		t.Helper()
		u, _ := founderOn(t, d).raw(t, `{"jsonrpc":"2.0","id":6,"method":"node.status","params":{}}`)["result"].(map[string]any)["update"].(map[string]any)
		if u == nil || u["done"] != float64(wantDone) || u["total"] != float64(2) || u["pct"] != float64(wantPct) {
			t.Fatalf("%s: %v, want %d of 2 done at %d%%", what, u, wantDone, wantPct)
		}
		each := map[string]any{}
		for _, m := range u["machines"].([]any) {
			each[m.(map[string]any)["node"].(string)] = m.(map[string]any)["pct"]
		}
		if want := map[string]any{d.nodes.Self: float64(wantMaster), "n-box": float64(wantBox)}; !maps.Equal(each, want) {
			t.Fatalf("%s: each machine's share %v, want %v", what, each, want)
		}
		if p := int(u["pct"].(float64)); p < last {
			t.Fatalf("%s: pct went back from %d to %d", what, last, p)
		} else {
			last = p
		}
	}
	step("pressed", 0, 0, 0, 0)
	state(`,"progress":10`)
	var kept string
	if err := d.db.QueryRow("SELECT value FROM meta WHERE name = ?", clusterUpdateKey).Scan(&kept); err != nil ||
		!strings.Contains(kept, `"shares":{"`+d.nodes.Self+`":10}`) {
		t.Fatalf("app.state's percent kept with the update at once: %q %v", kept, err)
	}
	step("the master's download at 10", 0, 5, 10, 0)
	state(`,"progress":100`)
	step("the master's download done", 0, 50, 100, 0)
	hear("0.42.0", new(20))
	step("the box's download at 20", 0, 60, 100, 20)
	hear("0.42.0", new(5))
	step("the box's download begun again", 0, 60, 100, 20)
	app.c.Close() // the master's app quits to install
	deadline := time.Now().Add(hangWait)
	for d.app.beat() != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	step("the master's app gone", 0, 60, 100, 20)

	cfg := d.cfg
	d.Close()
	var err error
	if d, err = Start(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	d.nodes.Version = "0.43.0+5d6e7f8" // the master started again on it, the box not heard since
	step("the master replaced", 1, 60, 100, 20)
	hear("0.42.0", nil)
	step("a heartbeat that tells no download", 1, 60, 100, 20)
	hear("0.42.0", new(80))
	step("the box's download at 80", 1, 90, 100, 80)
	d.nodes.Hear("n-box", runner.Beat{Version: d.nodes.Version, App: &runner.App{Version: "0.43.0", Channel: "stable"}}, time.Now())
	step("the box on it", 2, 100, 100, 100)
}

// A machine that cannot take the build is not waited for, nor counted as there: once the others are through, the update ends with it
// among the failed and why.
func TestAClusterUpdateEndsNamingAMachineThatCannotTakeTheBuild(t *testing.T) {
	d, _, _, app := clusterOf(t)
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	d.nodes.Build = &nodes.Build{Platform: runner.Platform()}
	for _, c := range []struct {
		name, want string
		beat       runner.Beat
	}{
		{"another platform", "it is plan9/mips, not the main computer's " + runner.Platform() + ": install Handline there",
			runner.Beat{Version: "v0", Platform: "plan9/mips"}},
		{"a build it refused", "it refused the main computer's build: its sha256 is x",
			runner.Beat{Version: "v0", Platform: runner.Platform(), BuildRefused: "its sha256 is x"}},
	} {
		d.nodes.Version = "0.42.1+1a2b3c4"
		d.nodes.Hear("n-box", c.beat, time.Now())
		d.pressUpdate()
		d.stepUpdate(time.Now())
		if u := d.clusterUpdate(); u == nil || u.Ended != 0 || !d.nodeUpdating("n-box") {
			t.Fatalf("%s, the master not there yet: %+v", c.name, u)
		}
		d.nodes.Version = "0.43.0+5d6e7f8"
		d.nodes.Hear("n-box", runner.Beat{}, time.Now()) // it has only said hello to the master started again
		d.stepUpdate(time.Now())
		if !d.nodeUpdating("n-box") {
			t.Fatalf("%s was judged before its first heartbeat: %+v", c.name, d.clusterUpdate())
		}
		d.nodes.Hear("n-box", c.beat, time.Now())
		if d.nodeUpdating("n-box") {
			t.Fatalf("%s is shown as updating", c.name)
		}
		d.stepUpdate(time.Now())
		u := d.clusterUpdate()
		if u == nil || u.Ended == 0 || len(u.Failed) != 1 || u.Failed[0].Node != "n-box" || u.Failed[0].Reason != c.want {
			t.Fatalf("%s: %+v, want ended with %q", c.name, u, c.want)
		}
		if done, total, _ := u.progress(); done != 1 || total != 2 {
			t.Fatalf("%s: %d of %d there", c.name, done, total)
		}
	}
}

// A lent Mac whose app is past the version has nothing to wait for: no update takes an app back.
func TestAClusterUpdateCountsAMacPastItsVersionAsThere(t *testing.T) {
	d, _, _, _ := clusterOf(t)
	d.nodes.Build, d.nodes.Version = &nodes.Build{Platform: runner.Platform()}, "0.43.0+5d6e7f8"
	d.nodes.Hear("n-box", runner.Beat{Version: "0.44.0-beta.1+9a8b7c6", Platform: "plan9/mips",
		App: &runner.App{Version: "0.44.0-beta.1", Channel: "beta"}}, time.Now())
	d.pressUpdate()
	d.stepUpdate(time.Now())
	if u := d.clusterUpdate(); u != nil && (u.Ended == 0 || len(u.Failed) != 0) || d.nodeUpdating("n-box") {
		t.Fatalf("%+v", u)
	}
}

// An account folder with no login left in it is no account of the master's own heartbeat, so its agents are told to log in.
func TestTheMastersHeartbeatLeavesOutAnAccountWithNoLogin(t *testing.T) {
	d, _, _, _ := clusterOf(t)
	dir, _ := team.AccountConfigDir(d.cfg.Home, "gone")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"gone@example.com"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	accts := team.Accounts{Home: d.cfg.Home}
	if accts.Email("gone") == "" || accts.MayStart("gone") {
		t.Fatalf("the folder names %q, may start %v", accts.Email("gone"), accts.MayStart("gone"))
	}
	for _, a := range d.look().accounts {
		if a.Name == "gone" {
			t.Fatalf("its heartbeat names %+v", a)
		}
	}
}
