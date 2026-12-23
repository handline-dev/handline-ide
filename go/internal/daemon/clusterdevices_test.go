package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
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
	cfg.UpdateEvery = time.Hour // each test steps Auto itself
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
	t.Parallel()
	d, own, box, app := clusterOf(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'RUNNING', 1, 'hl-a1'), ('a2', 'IDLE', 1, 'hl-a2'), ('a3', 'RUNNING', 1, '')",
		"INSERT INTO agent_state(agent, state, updated, terminal, closed_at) VALUES('a4', 'RUNNING', 1, 'hl-a4', 5)",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES('b1', 'RUNNING', 1, 'n-box:%1'), ('b2', 'IDLE', 1, 'n-box:%2')",
		"INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('b1', 'n-box', '%1', 1), ('b2', 'n-box', '%2', 1)",
	} {
		if _, err := d.db.Exec(string(q)); err != nil {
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
	t.Parallel()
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
	t.Parallel()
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

// An Update updates the machine it is pressed for: the master's own asks its Mac app on the connection app.state came on and answers
// with the app's answer; a lent machine's waits for its heartbeat, the master's app never asked, and is refused when none takes it.
func TestAnUpdateUpdatesOnlyTheMachineItIsPressedFor(t *testing.T) {
	t.Parallel()
	d, own, _, app := clusterOf(t)
	d.nodes.UpdateWait = 50 * time.Millisecond
	other := founderOn(t, d)
	update := updateFrom(t, other)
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
	r := answer(update(own), `"error":{"code":-32000,"message":"no such release","data":{"code":"refused"}}`)
	if gate := gateOf(r); gate != "app" || fmt.Sprint(r["error"].(map[string]any)["message"]) != "the Mac app did not install 0.43.0: no such release" {
		t.Fatalf("the app refuses: %v", r)
	}
	// The master has an update of its own; the box's Update is the box's alone: an ask of the master's app would wait for its answer.
	if r := <-update("box"); gateOf(r) != "build" || !strings.Contains(fmt.Sprint(r["error"]), "no heartbeat from it took the update") {
		t.Fatalf("a lent box, by its name, no heartbeat answered: %v", r)
	}
}

// The master's row shows its Update in progress from the moment it is asked: preparing while held, the app's own phase once it reports
// one, and nothing once the app stops updating, runs another version, or refuses the Update. A refusal on a lent machine also leaves
// it showing none.
func TestAMachinesRowShowsItsUpdateInProgress(t *testing.T) {
	t.Parallel()
	d, own, box, app := clusterOf(t)
	d.nodes.UpdateWait = 50 * time.Millisecond
	other, reader := founderOn(t, d), founderOn(t, d)
	update := updateFrom(t, other)
	state := func(params string) {
		t.Helper()
		if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":`+params+`}`); r["result"] == nil {
			t.Fatalf("app.state %s: %v", params, r)
		}
	}
	updating := func(dev string) string {
		t.Helper()
		return fmt.Sprint(rowsByDevice(t, reader)[dev]["updating"])
	}
	state(`{"version":"0.42.1","ready":"0.43.0","channel":"stable"}`)
	if got := updating(own); got != "<nil>" {
		t.Fatalf("before an Update: %s", got)
	}
	got := update(own)
	ask := app.read(t)
	if u := updating(own); u != "map[phase:preparing]" {
		t.Fatalf("while the app is asked: %s", u)
	}
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{}}`, ask["id"]))
	if r := <-got; r["result"] == nil {
		t.Fatalf("the app installs: %v", r)
	}
	state(`{"version":"0.42.1","ready":"0.43.0","channel":"stable","update":{"phase":"downloading","fraction":0.25}}`)
	if u := updating(own); u != "map[fraction:0.25 phase:downloading]" {
		t.Fatalf("the app's report: %s", u)
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","update":{"phase":"downloading","fraction":2}}}`); r["error"] == nil {
		t.Fatalf("a fraction past 1: %v", r)
	}
	state(`{"version":"0.42.1","ready":"0.43.0","channel":"stable"}`)
	if u := updating(own); u != "<nil>" {
		t.Fatalf("the app stopped updating: %s", u)
	}
	state(`{"version":"0.43.0","ready":"0.44.0","channel":"stable"}`)
	if u := updating(own); u != "<nil>" {
		t.Fatalf("the app on the new version: %s", u)
	}
	got = update(own)
	ask = app.read(t)
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"error":{"code":-32000,"message":"no such release","data":{"code":"refused"}}}`, ask["id"]))
	<-got
	if u := updating(own); u != "<nil>" {
		t.Fatalf("the app refused: %s", u)
	}
	if r := <-update(box); gateOf(r) != "build" {
		t.Fatalf("the box, no heartbeat took it: %v", r)
	}
	if u := updating(box); u != "<nil>" {
		t.Fatalf("the box refused: %s", u)
	}
	got = update(own)
	ask = app.read(t)
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{}}`, ask["id"]))
	<-got
	state(`{"version":"0.43.0","channel":"stable","update":{"phase":"installing"}}`)
	app.c.Close()
	for end := time.Now().Add(hangWait); d.app.beat() != nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the app's connection did not close")
		}
	}
	if u := updating(own); u != "map[phase:preparing]" {
		t.Fatalf("the app quit to install: %s", u)
	}
}

// updateFrom is device.update of a device sent on c, its answer on the channel once it comes.
func updateFrom(t *testing.T, c *client) func(dev string) chan map[string]any {
	return func(dev string) chan map[string]any {
		got := make(chan map[string]any, 1)
		line := `{"jsonrpc":"2.0","id":4,"method":"device.update","params":{"device":"` + dev + `","request_id":"u-` + dev + fmt.Sprint(time.Now().UnixNano()) + `"}}`
		go func() { got <- c.raw(t, line) }()
		return got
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
	t.Parallel()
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
	t.Parallel()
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

// With a newer release in the cluster, Auto has the master's app install it once no window is open there.
func TestAutoHasTheMastersAppInstallTheClustersNewestWhenIdle(t *testing.T) {
	t.Parallel()
	d, _, _, app := clusterOf(t)
	d.nodes.Version = "0.43.0+5d6e7f8"
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.43.0","ready":"0.44.0","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	done := d.autoUpdate(time.Now())
	ask := app.read(t)
	if fmt.Sprint(ask["params"]) != "map[idle:true version:0.44.0]" {
		t.Fatalf("Auto's ask of the master's app: %v", ask)
	}
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"error":{"code":-32000,"message":"a window is open","data":{"code":"refused"}}}`, ask["id"]))
	<-done
}

// An account folder with no login left in it is no account of the master's own heartbeat, so its agents are told to log in.
func TestTheMastersHeartbeatLeavesOutAnAccountWithNoLogin(t *testing.T) {
	t.Parallel()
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
