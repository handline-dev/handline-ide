package daemon

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// appShell is the Mac app around this daemon, as its shell tells it (app.state) on its own connection: the version it runs, the newer
// one its update channel has, that channel and its build's own, and that connection, on which the daemon asks it to install that one
// (app.update) or to use another channel (app.set_channel).
type appShell struct {
	mu           sync.Mutex
	conn         *rpc.Conn
	version      string
	ready        string
	channel      string
	own          string
	progress     *int          // how much of its update download is done, 0 to 100; nil while it downloads none
	wait         time.Duration // how long app.update may take to answer; 0 is appUpdateWait
	machine      func() string // the name of the machine it runs on, which its refusals say; nil is the name the computer gives itself
	readyChanged func()        // called when the version it has ready changes, as the master's Update offer reads it; nil for none
	progressed   func()        // called when its download percent changes, as a cluster update's progress reads it; nil for none
}

// where is the name of the app's machine: a refusal reaches the app on any machine of the cluster, so it names the one meant.
func (a *appShell) where() string {
	if a.machine != nil {
		if name := a.machine(); name != "" {
			return name
		}
	}
	return sysres.MachineName()
}

// appUpdateWait bounds the shell's answer to app.update, which it gives before it starts again.
const appUpdateWait = 30 * time.Second

// register adds app.state: only the founder's app on this machine's socket tells it.
func (a *appShell) register(s *rpc.Server) {
	s.Register("app.state", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if c.Remote != "" || c.Caller.Kind != "person" || c.HelloClient() != "electron" {
			return nil, rpc.Refused("app.state is the Mac app's own call, on "+a.where()+"'s socket", "app", "")
		}
		version, _ := p["version"].(string)
		if version == "" {
			return nil, rpc.BadRequestError("version is the app's version", "version", rpc.InvalidParams)
		}
		ready, _ := p["ready"].(string)
		channel, _ := p["channel"].(string)
		own, _ := p["own"].(string)
		var progress *int
		if n, ok := p["progress"].(json.Number); ok {
			if f, err := n.Float64(); err == nil {
				progress = pctOf(f)
			}
		}
		root := c.Root()
		a.mu.Lock()
		first, moved, notify := a.conn != root, a.ready != ready, a.readyChanged
		progressed, onProgress := !equalPct(a.progress, progress), a.progressed
		a.conn, a.version, a.ready, a.channel, a.own, a.progress = root, version, ready, channel, own, progress
		a.mu.Unlock()
		if moved && notify != nil {
			notify()
		}
		if progressed && onProgress != nil {
			onProgress()
		}
		if first {
			root.OnClose(func() { // an app gone has nothing to install
				a.mu.Lock()
				gone := a.conn == root
				moved, notify := gone && a.ready != "", a.readyChanged
				if gone {
					a.conn, a.ready, a.channel, a.own, a.progress = nil, "", "", "", nil
				}
				a.mu.Unlock()
				if moved && notify != nil {
					notify()
				}
			})
		}
		return map[string]any{}, nil
	}})
}

// readyVersion is the version the app's channel has for it to install, "" for none or no app: the master's own Update.
func (a *appShell) readyVersion() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ready
}

// downloadPct is how much of the app's update download is done, 0 to 100; nil while it downloads none or no app is open.
func (a *appShell) downloadPct() *int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.progress
}

// equalPct is whether two percents an app told are the same, none included.
func equalPct(a, b *int) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// pctOf is a percent an app told, kept within 0 to 100.
func pctOf(f float64) *int {
	p := int(min(max(f, 0), 100))
	return &p
}

// updatePct is node.status's update_pct of node: how much of its update download is done, as its Mac app tells it, the master's own
// through app.state, a lent one's through its newest heartbeat; nil when its app told none.
func (d *Daemon) updatePct(node string) *int {
	if node == d.nodes.Self {
		return d.app.downloadPct()
	}
	if b, _, ok := d.nodes.Heard(node); ok && b.App != nil && b.App.Progress != nil {
		return pctOf(float64(*b.App.Progress))
	}
	return nil
}

// macApp is the channel the app uses and its build's own; false when no app is open.
func (a *appShell) macApp() (settingsreg.MacApp, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return settingsreg.MacApp{Channel: a.channel, Own: a.own}, a.conn != nil
}

// setChannel asks the app to use the update channel pick ("" for its build's own) and returns once it saved it.
func (a *appShell) setChannel(pick string) error {
	a.mu.Lock()
	conn, channel, own, wait := a.conn, a.channel, a.own, a.wait
	a.mu.Unlock()
	switch {
	case conn == nil:
		return rpc.Refused("the Mac app is not open on "+a.where(), "app", "")
	case channel == "":
		return rpc.Refused("the Mac app on "+a.where()+" reads no updates (a build from a checkout)", "app", "")
	}
	if wait <= 0 {
		wait = appUpdateWait
	}
	var arg any
	if pick != "" {
		arg = pick
	}
	got, err := conn.Call("app.set_channel", map[string]any{"channel": arg}, wait)
	if err != nil {
		if re, ok := errors.AsType[*rpc.Error](err); ok {
			err = errors.New(re.Message)
		}
		return rpc.Refused("the Mac app did not take the channel: "+err.Error(), "app", "")
	}
	want := pick
	if want == "" {
		want = own
	}
	if now, _ := got["channel"].(string); now != want {
		return rpc.Refused(fmt.Sprintf("the Mac app reads %q, not %s", now, want), "app", "")
	}
	a.mu.Lock()
	if a.conn == conn {
		a.channel = want
	}
	a.mu.Unlock()
	return nil
}

// update asks the app to install to, the cluster's newest release, and returns its answer, which it gives before it starts again.
func (a *appShell) update(to string) error {
	return a.ask(to, installNow)
}

// installIdle asks the app to install to only while no window of it is open (Auto), and returns its answer.
func (a *appShell) installIdle(to string) error {
	return a.ask(to, installIdle)
}

// installWhen is when app.update installs: at once, or only while no window of the app is open.
type installWhen bool

const (
	installNow  installWhen = false
	installIdle installWhen = true
)

func (a *appShell) ask(to string, when installWhen) error {
	a.mu.Lock()
	conn := a.conn
	a.mu.Unlock()
	switch {
	case conn == nil:
		return rpc.Refused("the Mac app is not open on "+a.where(), "app", "")
	case to == "":
		return rpc.Refused("it runs the newest version", "build", "")
	}
	return a.install(conn, to, when)
}

// install is app.update of version on conn, with the app's answer as a refusal when it gave none.
func (a *appShell) install(conn *rpc.Conn, version string, when installWhen) error {
	a.mu.Lock()
	wait := a.wait
	a.mu.Unlock()
	if wait <= 0 {
		wait = appUpdateWait
	}
	p := map[string]any{"version": version}
	if when == installIdle {
		p["idle"] = true
	}
	if _, err := conn.Call("app.update", p, wait); err != nil {
		if re, ok := errors.AsType[*rpc.Error](err); ok {
			err = errors.New(re.Message)
		}
		return rpc.Refused("the Mac app did not install "+version+": "+err.Error(), "app", "")
	}
	return nil
}

// ownName is the one name of this daemon's machine, its device's: a refusal names it, since its reader may sit at another machine.
func (d *Daemon) ownName() string { return sysres.OwnName(d.db, d.cfg.Home) }

// updateDevice is device.update: the master's own machine through its Mac app, a lent one through its heartbeat.
func (d *Daemon) updateDevice(device string) error {
	var node string
	if err := d.db.QueryRow("SELECT id FROM nodes WHERE device = ?", device).Scan(&node); errors.Is(err, sql.ErrNoRows) {
		return rpc.Refused("only a Mac or a server that joined takes the master's build", "kind", "")
	} else if err != nil {
		return err
	}
	if node == d.nodes.Self {
		return d.app.update(d.newestVersion())
	}
	return d.nodes.UpdateNode(node)
}

// macApp is node's Mac app as it reported itself, false for none open: only the master's own machine picks a channel, as every
// other Mac's app runs the master's release.
func (d *Daemon) macApp(node string) (settingsreg.MacApp, bool) {
	if node != d.nodes.Self {
		return settingsreg.MacApp{}, false
	}
	return d.app.macApp()
}

// setAppChannel is setting.set of a device's update_channel: the master's own machine's, through its Mac app.
func (d *Daemon) setAppChannel(node, pick string) error {
	if node != d.nodes.Self {
		return rpc.Refused("only the master's Mac app picks a channel, the others run its version", "app", "")
	}
	return d.app.setChannel(pick)
}

// setNode is setting.set of a machine's on or cpu_limit_pct, on the device that lends it.
func (d *Daemon) setNode(node, person string, on *bool, cpuLimit *int64, actor map[string]any) error {
	if d.dev == nil {
		return rpc.NotFoundError("no device lends machine " + node)
	}
	return d.dev.SetMachine(node, person, devices.NodeSet{On: on, CPULimit: cpuLimit}, actor, d.hub.Emit)
}

// nodeMem is a machine's memory in use in percent: the master's from its own sampler, a lent one's from its newest heartbeat; nil when
// not measured.
func (d *Daemon) nodeMem(node string) *int {
	if node == d.nodes.Self {
		if d.load == nil {
			return nil
		}
		if m := d.load.LatestMachine(); m != nil {
			return devices.Percent(float64(m.RAMTotal-m.RAMFree), float64(m.RAMTotal))
		}
		return nil
	}
	if b, _, ok := d.nodes.Heard(node); ok {
		return devices.Percent(float64(b.Load.RAMTotal-b.Load.RAMFree), float64(b.Load.RAMTotal))
	}
	return nil
}

// machineAgents fills v's agents from query's rows (agent, working): their keys, how many, and how many work.
func machineAgents(db *sql.DB, v *devices.Machine, query string, args ...any) error {
	rows, err := db.QueryContext(context.Background(), query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var agent string
		var working bool
		if err := rows.Scan(&agent, &working); err != nil {
			return err
		}
		v.Keys = append(v.Keys, agent)
		v.Agents++
		if working {
			v.Working++
		}
	}
	return rows.Err()
}

// machineView is a machine's row on the Cluster page: the master's from its own sampler and app, a lent one's from its newest heartbeat.
func (d *Daemon) machineView(node string) *devices.Machine {
	v := &devices.Machine{Online: d.nodes.State(node).Up}
	var err error
	if node == d.nodes.Self {
		v.Version, v.UpdateTo = d.nodes.Version, d.newestVersion()
		if d.load != nil {
			if cpu, _, ok := d.load.Busy(); ok {
				v.CPU = devices.Percent(cpu, 100)
			}
			if m := d.load.LatestMachine(); m != nil {
				v.Cores, v.RAMTotal = m.Cores, m.RAMTotal
			}
		}
		v.Mem = d.nodeMem(node)
		err = machineAgents(d.db, v, `SELECT agent, state = 'RUNNING' FROM agent_state
			WHERE terminal IS NOT NULL AND terminal != '' AND instr(terminal, ':') = 0 AND COALESCE(closed_at, 0) = 0 ORDER BY agent`)
	} else {
		if b, _, ok := d.nodes.Heard(node); ok {
			v.Version, v.UpdateTo = b.Version, d.nodes.UpdateTo(b)
			if b.Load.CPU != nil {
				v.CPU = devices.Percent(*b.Load.CPU, 100)
			}
			v.Cores, v.RAMTotal = b.Load.Cores, b.Load.RAMTotal
		}
		v.Mem = d.nodeMem(node)
		err = machineAgents(d.db, v, `SELECT s.agent, COALESCE(a.state = 'RUNNING' AND COALESCE(a.closed_at, 0) = 0, 0) FROM node_sessions s
			LEFT JOIN agent_state a ON a.agent = s.agent WHERE s.node = ? ORDER BY s.agent`, node)
	}
	if err != nil {
		d.cfg.Log("devices: the agents on %s were not counted: %v", node, err)
	}
	return v
}
